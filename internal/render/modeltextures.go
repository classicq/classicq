// Copyright (C) 1996-1997 Id Software, Inc.
//
// This program is free software; you can redistribute it and/or
// modify it under the terms of the GNU General Public License
// as published by the Free Software Foundation; either version 2
// of the License, or (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
//
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package render

import (
	"fmt"

	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// the textures of the models: replacement images, the pixels from the model
// files and their fullbright masks

func (r *Renderer) loadExternalTexture(mod *model.Model, tx *model.Texture, mode int, mapName, groupName string) int {
	if mod.BSPVersion == model.BSPVersionHL {
		return 0
	}

	if mod.IsWorld {
		if externalWorldTextures.Float() == 0 {
			return 0
		}
	} else {
		if externalBModelTextures.Float() == 0 {
			return 0
		}
	}

	name := tx.Name

	if mod.IsWorld {
		if tx.Tex = r.loadTextureImage(fmt.Sprintf("textures/%s/%s", mapName, name), name, 0, 0, mode); tx.Tex != 0 {
			if !mod.IsTurbTexture(name) {
				tx.Fullbright = r.loadTextureImage(fmt.Sprintf("textures/%s/%s_luma", mapName, name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|texLuma)
			}
		} else {
			if groupName != "" {
				if tx.Tex = r.loadTextureImage(fmt.Sprintf("textures/%s/%s", groupName, name), name, 0, 0, mode); tx.Tex != 0 {
					if !mod.IsTurbTexture(name) {
						tx.Fullbright = r.loadTextureImage(fmt.Sprintf("textures/%s/%s_luma", groupName, name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|texLuma)
					}
				}
			}
		}
	} else {
		if tx.Tex = r.loadTextureImage(fmt.Sprintf("textures/bmodels/%s", name), name, 0, 0, mode); tx.Tex != 0 {
			if !mod.IsTurbTexture(name) {
				tx.Fullbright = r.loadTextureImage(fmt.Sprintf("textures/bmodels/%s_luma", name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|texLuma)
			}
		}
	}

	if tx.Tex == 0 {
		if tx.Tex = r.loadTextureImage(fmt.Sprintf("textures/%s", name), name, 0, 0, mode); tx.Tex != 0 {
			if !mod.IsTurbTexture(name) {
				tx.Fullbright = r.loadTextureImage(fmt.Sprintf("textures/%s_luma", name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|texLuma)
			}
		}
	}

	if tx.Fullbright != 0 {
		tx.IsLuma = 1
	}

	return tx.Tex
}

// a width by height checkerboard of 16 pixel squares, scaled down with the
// mip level
func checkerboard(width, height, step int) []byte {
	d := make([]byte, width*height)
	for y := range height {
		for x := range width {
			if (qmath.Btoi(x&step != 0) ^ qmath.Btoi(y&step != 0)) != 0 {
				d[y*width+x] = 0x0e
			} else {
				d[y*width+x] = 0
			}
		}
	}
	return d
}

// LoadModelTexture loads a texture of a map or brush model from its miptex
// record mt; noData is set when the map has no pixels. Replacement images
// are looked up under the map name and the map group.
func (r *Renderer) LoadModelTexture(mod *model.Model, tx *model.Texture, mt []byte, offsets [model.MipLevels]uint32, noData bool, mapName, groupName string) {
	if !noData && offsets[0] != 0 {
		pixel := mt[offsets[0]+((tx.Height*tx.Width)>>1)]
		tx.Color = 255<<24 + r.paletteRGBA[pixel]&0xffffff
	}

	if mod.IsWorld && mod.BSPVersion != model.BSPVersionHL && model.IsSkyTexture(tx.Name) {
		if noData {
			r.initSky(checkerboard(int(tx.Width), int(tx.Height), 16))
		} else {
			r.initSky(mt[offsets[0]:])
		}

		return
	}

	noScaleFlag := 0
	if (scaleModelTextures.Float() == 0 && !mod.IsWorld) ||
		(scaleTurbTextures.Float() == 0 && mod.IsTurbTexture(tx.Name)) {
		noScaleFlag = texNoScale
	}
	texMode := texMipmap | noScaleFlag
	mipTexLevel := 0
	if noScaleFlag == 0 {
		mipTexLevel = int(miptexLevel.Float())
	}

	if r.loadExternalTexture(mod, tx, texMode, mapName, groupName) != 0 {
		return
	}

	if mod.BSPVersion == model.BSPVersionHL {
		if data := model.WadTexture(mt); data != nil {
			fs.NetPath = ""
			alphaFlag := 0
			if model.IsAlphaTexture(tx.Name) {
				alphaFlag = texAlpha
			}
			tx.Tex = r.loadTexturePixels(data, tx.Name, int(tx.Width), int(tx.Height), texMode|alphaFlag)
			return
		}
	}

	var texName string
	var width, height int
	var data []byte

	if !noData && offsets[0] != 0 {
		texName = tx.Name
		width = int(tx.Width) >> mipTexLevel
		height = int(tx.Height) >> mipTexLevel
		data = mt[offsets[mipTexLevel]:]
	} else {
		// C points at the checkerboard mip and then draws a fresh one over it
		texName = model.NoTexture.Name
		width = 32 >> mipTexLevel
		height = 32 >> mipTexLevel
		data = checkerboard(width, height, 16/(1<<mipTexLevel))
	}
	brightenFlag := 0
	if r.mapLightMode == 2 {
		brightenFlag = texBrighten
	}
	alphaFlag := 0
	if model.IsAlphaTexture(tx.Name) {
		alphaFlag = texAlpha
	}
	tx.Tex = r.loadTexture(texName, width, height, data, texMode|brightenFlag|alphaFlag, 1)
	if !mod.IsTurbTexture(tx.Name) && hasFullbrights(data, width*height) {
		tx.Fullbright = r.loadTexture(fmt.Sprintf("@fb_%s", texName), width, height, data, texMode|texFullbright, 1)
	}
}

func hasFullbrights(pixels []byte, size int) bool {
	for i := range size {
		if pixels[i] >= 224 {
			return true
		}
	}

	return false
}

func (r *Renderer) loadExternalSkin(mod *model.Model, identifier string, fbTexNum *int) int {
	if mod.Hint == model.HintEyes || mod.Hint == model.HintBackpack {
		*fbTexNum = 0
		return 0
	}

	texMode := texMipmap
	if scaleModelTextures.Float() == 0 {
		texMode |= texNoScale
	}

	loadPath := qtext.Truncate(fmt.Sprintf("textures/models/%s", identifier), 64)
	texNum := r.loadTextureImage(loadPath, identifier, 0, 0, texMode)

	if texNum == 0 {
		loadPath = qtext.Truncate(fmt.Sprintf("textures/%s", identifier), 64)
		texNum = r.loadTextureImage(loadPath, identifier, 0, 0, texMode)
	}

	*fbTexNum = 0
	return texNum
}

// LoadModelSkin returns the texture of an alias model skin and its fullbright
// mask, or 0.
func (r *Renderer) LoadModelSkin(mod *model.Model, identifier string, width, height int, pixels []byte) (texNum, fbTexNum int) {
	texMode := texMipmap
	if scaleModelTextures.Float() == 0 && !mod.IsWorld {
		texMode |= texNoScale
	}

	if texNum = r.loadExternalSkin(mod, identifier, &fbTexNum); texNum == 0 {
		texNum = r.loadTexture(identifier, width, height, pixels, texMode, 1)

		if hasFullbrights(pixels, width*height) {
			fbTexNum = r.loadTexture(fmt.Sprintf("@fb_%s", identifier), width, height, pixels, texMode|texFullbright, 1)
		}
	}

	return texNum, fbTexNum
}

func (r *Renderer) loadExternalSpriteSkin(mod *model.Model, identifier string) int {
	texMode := texMipmap | texAlpha
	if scaleModelTextures.Float() == 0 && !mod.IsWorld {
		texMode |= texNoScale
	}

	loadPath := qtext.Truncate(fmt.Sprintf("textures/sprites/%s", identifier), 64)
	texNum := r.loadTextureImage(loadPath, identifier, 0, 0, texMode)

	if texNum == 0 {
		loadPath = qtext.Truncate(fmt.Sprintf("textures/%s", identifier), 64)
		texNum = r.loadTextureImage(loadPath, identifier, 0, 0, texMode)
	}

	return texNum
}

// LoadSpriteFrame returns the texture of a sprite frame.
func (r *Renderer) LoadSpriteFrame(mod *model.Model, identifier string, width, height int, pixels []byte) int {
	texMode := texMipmap | texAlpha
	if scaleModelTextures.Float() == 0 && !mod.IsWorld {
		texMode |= texNoScale
	}

	texNum := r.loadExternalSpriteSkin(mod, identifier)
	if texNum == 0 {
		texNum = r.loadTexture(identifier, width, height, pixels, texMode, 1)
	}

	return texNum
}
