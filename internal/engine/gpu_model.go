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

package engine

import (
	"fmt"

	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// the textures of the models: replacement images, the pixels from the model
// files and their fullbright masks

func Mod_LoadExternalTexture(model *model_t, tx *texture_t, mode int) int {
	if model.bspversion == HL_BSPVERSION {
		return 0
	}

	if model.isworldmodel {
		if gl_externalTextures_world.Float() == 0 {
			return 0
		}
	} else {
		if gl_externalTextures_bmodels.Float() == 0 {
			return 0
		}
	}

	name := tx.name
	mapname := TP_MapName()
	groupname := TP_GetMapGroupName(mapname, nil)

	if model.isworldmodel {
		if tx.gl_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s/%s", mapname, name), name, 0, 0, mode); tx.gl_texturenum != 0 {
			if !ISTURBTEX(model, name) {
				tx.fb_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s/%s_luma", mapname, name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|TEX_LUMA)
			}
		} else {
			if groupname != "" {
				if tx.gl_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s/%s", groupname, name), name, 0, 0, mode); tx.gl_texturenum != 0 {
					if !ISTURBTEX(model, name) {
						tx.fb_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s/%s_luma", groupname, name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|TEX_LUMA)
					}
				}
			}
		}
	} else {
		if tx.gl_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/bmodels/%s", name), name, 0, 0, mode); tx.gl_texturenum != 0 {
			if !ISTURBTEX(model, name) {
				tx.fb_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/bmodels/%s_luma", name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|TEX_LUMA)
			}
		}
	}

	if tx.gl_texturenum == 0 {
		if tx.gl_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s", name), name, 0, 0, mode); tx.gl_texturenum != 0 {
			if !ISTURBTEX(model, name) {
				tx.fb_texturenum = R_LoadTextureImage(fmt.Sprintf("textures/%s_luma", name), fmt.Sprintf("@fb_%s", name), 0, 0, mode|TEX_LUMA)
			}
		}
	}

	if tx.fb_texturenum != 0 {
		tx.isLumaTexture = 1
	}

	return tx.gl_texturenum
}

// a width by height checkerboard of 16 pixel squares, scaled down with the
// mip level
func mod_checkerboard(width, height, step int) []byte {
	d := make([]byte, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if (qmath.Btoi(x&step != 0) ^ qmath.Btoi(y&step != 0)) != 0 {
				d[y*width+x] = 0x0e
			} else {
				d[y*width+x] = 0
			}
		}
	}
	return d
}

// Loads a texture of a map or brush model. mt is its miptex record, offsets
// the mip offsets read from it, nodata is set when the map has no pixels.
func R_LoadModelTexture(model *model_t, tx *texture_t, mt []byte, offsets [MIPLEVELS]uint32, nodata int) {
	if nodata == 0 && offsets[0] != 0 {
		pixel := mt[offsets[0]+((tx.height*tx.width)>>1)]
		tx.colour = 255<<24 + d_8to24table[pixel]&0xffffff
	}

	if model.isworldmodel && model.bspversion != HL_BSPVERSION && ISSKYTEX(tx.name) {
		if nodata != 0 {
			R_InitSky(mod_checkerboard(int(tx.width), int(tx.height), 16))
		} else {
			R_InitSky(mt[offsets[0]:])
		}

		return
	}

	noscale_flag := 0
	if (gl_scaleModelTextures.Float() == 0 && !model.isworldmodel) ||
		(gl_scaleTurbTextures.Float() == 0 && ISTURBTEX(model, tx.name)) {
		noscale_flag = TEX_NOSCALE
	}
	texmode := TEX_MIPMAP | noscale_flag
	mipTexLevel := 0
	if noscale_flag == 0 {
		mipTexLevel = int(gl_miptexLevel.Float())
	}

	if Mod_LoadExternalTexture(model, tx, texmode) != 0 {
		return
	}

	if model.bspversion == HL_BSPVERSION {
		if data := mod_texwads.Load(mt); data != nil {
			fs.NetPath = ""
			alpha_flag := 0
			if ISALPHATEX(model, tx.name) {
				alpha_flag = TEX_ALPHA
			}
			tx.gl_texturenum = R_LoadTexturePixels(data, tx.name, int(tx.width), int(tx.height), texmode|alpha_flag)
			return
		}
	}

	var texname string
	var width, height int
	var data []byte

	if nodata == 0 && offsets[0] != 0 {
		texname = tx.name
		width = int(tx.width) >> mipTexLevel
		height = int(tx.height) >> mipTexLevel
		data = mt[offsets[mipTexLevel]:]
	} else {
		// C points at the checkerboard mip and then draws a fresh one over it
		texname = r_notexture_mip.name
		width = 32 >> mipTexLevel
		height = 32 >> mipTexLevel
		data = mod_checkerboard(width, height, 16/(1<<mipTexLevel))
	}
	brighten_flag := 0
	if lightmode == 2 {
		brighten_flag = TEX_BRIGHTEN
	}
	alpha_flag := 0
	if ISALPHATEX(model, tx.name) {
		alpha_flag = TEX_ALPHA
	}
	tx.gl_texturenum = R_LoadTexture(texname, width, height, data, texmode|brighten_flag|alpha_flag, 1)
	if !ISTURBTEX(model, tx.name) && Img_HasFullbrights(data, width*height) {
		tx.fb_texturenum = R_LoadTexture(fmt.Sprintf("@fb_%s", texname), width, height, data, texmode|TEX_FULLBRIGHT, 1)
	}
}

func Img_HasFullbrights(pixels []byte, size int) bool {
	for i := 0; i < size; i++ {
		if pixels[i] >= 224 {
			return true
		}
	}

	return false
}

func Mod_LoadExternalSkin(model *model_t, identifier string, fb_texnum *int) int {
	if model.modhint == MOD_EYES || model.modhint == MOD_BACKPACK {
		*fb_texnum = 0
		return 0
	}

	texmode := TEX_MIPMAP
	if gl_scaleModelTextures.Float() == 0 {
		texmode |= TEX_NOSCALE
	}

	loadpath := qtext.Truncate(fmt.Sprintf("textures/models/%s", identifier), 64)
	texnum := R_LoadTextureImage(loadpath, identifier, 0, 0, texmode)

	if texnum == 0 {
		loadpath = qtext.Truncate(fmt.Sprintf("textures/%s", identifier), 64)
		texnum = R_LoadTextureImage(loadpath, identifier, 0, 0, texmode)
	}

	*fb_texnum = 0
	return texnum
}

// Returns the texture of an alias model skin and its fullbright mask, or 0.
func R_LoadModelSkin(model *model_t, identifier string, width, height int, pixels []byte) (gl_texnum, fb_texnum int) {
	texmode := TEX_MIPMAP
	if gl_scaleModelTextures.Float() == 0 && !model.isworldmodel {
		texmode |= TEX_NOSCALE
	}

	if gl_texnum = Mod_LoadExternalSkin(model, identifier, &fb_texnum); gl_texnum == 0 {
		gl_texnum = R_LoadTexture(identifier, width, height, pixels, texmode, 1)

		if Img_HasFullbrights(pixels, width*height) {
			fb_texnum = R_LoadTexture(fmt.Sprintf("@fb_%s", identifier), width, height, pixels, texmode|TEX_FULLBRIGHT, 1)
		}
	}

	return gl_texnum, fb_texnum
}

func Mod_LoadExternalSpriteSkin(model *model_t, identifier string) int {
	texmode := TEX_MIPMAP | TEX_ALPHA
	if gl_scaleModelTextures.Float() == 0 && !model.isworldmodel {
		texmode |= TEX_NOSCALE
	}

	loadpath := qtext.Truncate(fmt.Sprintf("textures/sprites/%s", identifier), 64)
	texnum := R_LoadTextureImage(loadpath, identifier, 0, 0, texmode)

	if texnum == 0 {
		loadpath = qtext.Truncate(fmt.Sprintf("textures/%s", identifier), 64)
		texnum = R_LoadTextureImage(loadpath, identifier, 0, 0, texmode)
	}

	return texnum
}

func R_LoadModelSpriteFrame(model *model_t, identifier string, width, height int, pixels []byte) int {
	texmode := TEX_MIPMAP | TEX_ALPHA
	if gl_scaleModelTextures.Float() == 0 && !model.isworldmodel {
		texmode |= TEX_NOSCALE
	}

	texnum := Mod_LoadExternalSpriteSkin(model, identifier)
	if texnum == 0 {
		texnum = R_LoadTexture(identifier, width, height, pixels, texmode, 1)
	}

	return texnum
}
