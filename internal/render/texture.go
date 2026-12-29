// Copyright (C) 2026 classicQ contributors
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
	"errors"
	"os"
	"unsafe"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

const (
	texComplain   = 1
	texMipmap     = 2
	texAlpha      = 4
	texLuma       = 8
	texFullbright = 16
	texNoScale    = 32
	texBrighten   = 64
	texNoCompress = 128

	maxNamedTextures = 16384
)

// the color bytes of an RGBA pixel read as a little endian word
const colorMaskRGBA = 0x00ffffff

const maxTextures = 16384

type texEntry struct {
	tex    *sdl.GPUTexture
	width  uint32
	height uint32
	prefs  int
}

// namedTexture is a texture kept under an identifier, to be found again.
type namedTexture struct {
	texNum                    int
	identifier                string
	width, height             int
	scaledWidth, scaledHeight int
	mode                      int
	crc                       uint32
	bpp                       int
}

var picMip = cvar.Var{Name: "gl_picmip", Default: "0"}
var lerpImages = cvar.Var{Name: "gl_lerpimages", Default: "1"}
var textureMode = cvar.Var{Name: "gl_texturemode", Default: "gl_nearest"}

func mipLevels(w, h uint32) uint32 {
	levels := uint32(1)
	m := max(h, w)

	for m > 1 {
		m >>= 1
		levels++
	}
	return levels
}

func (r *Renderer) createTextureRGBA(rgba []byte, width, height uint32, mipmap int) *sdl.GPUTexture {
	device := r.device

	if device == nil || rgba == nil || width == 0 || height == 0 {
		return nil
	}

	var ci sdl.GPUTextureCreateInfo
	ci.Type = sdl.GPU_TEXTURETYPE_2D
	ci.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	ci.Usage = sdl.GPU_TEXTUREUSAGE_SAMPLER
	ci.Width = width
	ci.Height = height
	ci.LayerCountOrDepth = 1
	ci.NumLevels = 1
	ci.SampleCount = sdl.GPU_SAMPLECOUNT_1

	if mipmap != 0 {
		// mip chain generated on GPU, needs color target usage
		ci.Usage |= sdl.GPU_TEXTUREUSAGE_COLOR_TARGET
		ci.NumLevels = mipLevels(width, height)
	}

	tex := sdl.CreateGPUTexture(device, &ci)
	if tex == nil {
		console.Printf("GPU: texture create failed: %s\n", sdl.GetError())
		return nil
	}

	var tci sdl.GPUTransferBufferCreateInfo
	tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
	tci.Size = width * height * 4
	tbuf := sdl.CreateGPUTransferBuffer(device, &tci)
	if tbuf == nil {
		sdl.ReleaseGPUTexture(device, tex)
		return nil
	}

	mapped := sdl.MapGPUTransferBuffer(device, tbuf, false)
	if mapped == nil {
		sdl.ReleaseGPUTransferBuffer(device, tbuf)
		sdl.ReleaseGPUTexture(device, tex)
		return nil
	}
	copy(unsafe.Slice((*byte)(mapped), width*height*4), rgba)
	sdl.UnmapGPUTransferBuffer(device, tbuf)

	cmdBuf := sdl.AcquireGPUCommandBuffer(device)
	if cmdBuf == nil {
		sdl.ReleaseGPUTransferBuffer(device, tbuf)
		sdl.ReleaseGPUTexture(device, tex)
		return nil
	}

	copyPass := sdl.BeginGPUCopyPass(cmdBuf)

	var transfer sdl.GPUTextureTransferInfo
	transfer.TransferBuffer = tbuf

	var region sdl.GPUTextureRegion
	region.Texture = tex
	region.W = width
	region.H = height
	region.D = 1

	sdl.UploadToGPUTexture(copyPass, &transfer, &region, false)
	sdl.EndGPUCopyPass(copyPass)

	if mipmap != 0 && ci.NumLevels > 1 {
		sdl.GenerateMipmapsForGPUTexture(cmdBuf, tex)
	}

	sdl.SubmitGPUCommandBuffer(cmdBuf)
	sdl.ReleaseGPUTransferBuffer(device, tbuf)
	r.trackUpload(width * height * 4)

	return tex
}

func (r *Renderer) setTexture(texNum int, tex *sdl.GPUTexture, width, height uint32, prefs int) {
	device := r.device

	if texNum < 0 || texNum >= maxTextures {
		console.Printf("GPU: texnum %d out of range\n", texNum)
		if tex != nil && device != nil {
			sdl.ReleaseGPUTexture(device, tex)
		}
		return
	}

	if r.texTable[texNum].tex != nil && device != nil {
		sdl.ReleaseGPUTexture(device, r.texTable[texNum].tex)
	}

	r.texTable[texNum].tex = tex
	r.texTable[texNum].width = width
	r.texTable[texNum].height = height
	r.texTable[texNum].prefs = prefs
}

func (r *Renderer) setTexturePrefs(texNum int, prefs int) {
	if texNum >= 0 && texNum < maxTextures {
		r.texTable[texNum].prefs = prefs
	}
}

// updateTextureRGBA is the per-frame refresh of the netgraph. It reuses the
// texture when the dimensions match.
func (r *Renderer) updateTextureRGBA(texNum int, rgba []byte, width, height uint32, prefs int) {
	device := r.device

	if device == nil || texNum < 0 || texNum >= maxTextures {
		return
	}

	e := &r.texTable[texNum]
	if e.tex == nil || e.width != width || e.height != height {
		r.setTexture(texNum, r.createTextureRGBA(rgba, width, height, 0), width, height, prefs)
		return
	}

	e.prefs = prefs

	var tci sdl.GPUTransferBufferCreateInfo
	tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
	tci.Size = width * height * 4
	tbuf := sdl.CreateGPUTransferBuffer(device, &tci)
	if tbuf == nil {
		return
	}

	mapped := sdl.MapGPUTransferBuffer(device, tbuf, false)
	if mapped == nil {
		sdl.ReleaseGPUTransferBuffer(device, tbuf)
		return
	}
	copy(unsafe.Slice((*byte)(mapped), width*height*4), rgba)
	sdl.UnmapGPUTransferBuffer(device, tbuf)

	cmdBuf := sdl.AcquireGPUCommandBuffer(device)
	if cmdBuf == nil {
		sdl.ReleaseGPUTransferBuffer(device, tbuf)
		return
	}

	copyPass := sdl.BeginGPUCopyPass(cmdBuf)

	var transfer sdl.GPUTextureTransferInfo
	transfer.TransferBuffer = tbuf

	var region sdl.GPUTextureRegion
	region.Texture = e.tex
	region.W = width
	region.H = height
	region.D = 1

	// cycle avoids stalling on the previous frame still sampling it
	sdl.UploadToGPUTexture(copyPass, &transfer, &region, true)
	sdl.EndGPUCopyPass(copyPass)
	sdl.SubmitGPUCommandBuffer(cmdBuf)
	sdl.ReleaseGPUTransferBuffer(device, tbuf)
	r.trackUpload(width * height * 4)
}

func (r *Renderer) lookupTexture(texNum int, prefs *int) *sdl.GPUTexture {
	if texNum < 0 || texNum >= maxTextures || r.texTable[texNum].tex == nil {
		return nil
	}
	if prefs != nil {
		*prefs = r.texTable[texNum].prefs
	}
	return r.texTable[texNum].tex
}

func (r *Renderer) whiteTexture() int {
	return r.whiteTexNum
}

func (r *Renderer) initTextureTable() {
	white := []byte{255, 255, 255, 255}

	r.texTable = [maxTextures]texEntry{}

	if r.whiteTexNum == 0 {
		r.whiteTexNum = r.nextTexNum
		r.nextTexNum++
	}
	tex := r.createTextureRGBA(white, 1, 1, 0)
	r.setTexture(r.whiteTexNum, tex, 1, 1, 0)
}

func (r *Renderer) shutdownTextureTable() {
	device := r.device

	for i := range maxTextures {
		if r.texTable[i].tex != nil && device != nil {
			sdl.ReleaseGPUTexture(device, r.texTable[i].tex)
		}
		r.texTable[i].tex = nil
	}
}

func (r *Renderer) bind(texNum int) {
	r.boundTexture = texNum
}

func scaleDimensions(width, height int, scaledWidth, scaledHeight *int, mode int) {
	w, h := width, height

	// NPOT is native now, only picmip and the size cap remain
	if mode&texMipmap != 0 && mode&texNoScale == 0 {
		shift := int(qtext.Bound(float32(0), picMip.Float(), float32(16)))
		w >>= shift
		h >>= shift
		if float32(w) > maxSize.Float() {
			w = int(maxSize.Float())
		}
		if float32(h) > maxSize.Float() {
			h = int(maxSize.Float())
		}
	} else {
		if w > maxSizeDefault {
			w = maxSizeDefault
		}
		if h > maxSizeDefault {
			h = maxSizeDefault
		}
	}

	*scaledWidth = max(1, w)
	*scaledHeight = max(1, h)
}

func prefsForTextureMode() int {
	s := textureMode.String()
	prefs := 0

	if qtext.CompareFold(s, "gl_nearest") != 0 && qtext.CompareFoldN(s, "gl_nearest_", 11) != 0 {
		prefs |= prefLinear
	}

	if qtext.CompareFold(s, "gl_nearest_mipmap_nearest") == 0 || qtext.CompareFold(s, "gl_linear_mipmap_nearest") == 0 {
		prefs |= prefMipNearest
	} else if qtext.CompareFold(s, "gl_nearest_mipmap_linear") == 0 || qtext.CompareFold(s, "gl_linear_mipmap_linear") == 0 {
		prefs |= prefMipLinear
	}

	return prefs
}

func prefsForMode(mode int) int {
	return prefsForTextureMode()
}

// data is RGBA, 4 bytes per pixel
func (r *Renderer) upload32(data []byte, width, height int, mode int) {
	var scaledWidth, scaledHeight int

	scaleDimensions(width, height, &scaledWidth, &scaledHeight, mode)

	pixels := data
	if scaledWidth != width || scaledHeight != height {
		scaled := make([]byte, scaledWidth*scaledHeight*4)
		image.Resample(data, width, height, scaled, scaledWidth, scaledHeight, 4, lerpImages.Float() != 0)
		pixels = scaled
	}

	tex := r.createTextureRGBA(pixels, uint32(scaledWidth), uint32(scaledHeight), qmath.Btoi(mode&texMipmap != 0))
	r.setTexture(r.boundTexture, tex, uint32(scaledWidth), uint32(scaledHeight), prefsForMode(mode))
}

func (r *Renderer) upload8(data []byte, width, height int, mode int) {
	hasAlpha := 0

	size := width * height
	buf := make([]byte, size*4)

	table := &r.paletteRGBA
	if mode&texBrighten != 0 {
		table = &r.paletteRGBABright
	}

	put := func(i int, v uint32) {
		buf[i*4+0] = byte(v)
		buf[i*4+1] = byte(v >> 8)
		buf[i*4+2] = byte(v >> 16)
		buf[i*4+3] = byte(v >> 24)
	}

	if mode&texFullbright != 0 {
		mode |= texAlpha
		for i := range size {
			if data[i] < 224 {
				put(i, table[data[i]]&colorMaskRGBA) // zero alpha
			} else {
				put(i, table[data[i]])
			}
		}
	} else {
		for i := range size {
			put(i, table[data[i]])
			if data[i] == 255 {
				hasAlpha = 1
			}
		}
		if mode&texAlpha != 0 && hasAlpha == 0 {
			mode &^= texAlpha
		}
	}

	r.upload32(buf, width, height, mode)
}

func (r *Renderer) findTexture(identifier string) *namedTexture {
	for i := 0; i < r.numNamedTextures; i++ {
		if qtext.Truncate(identifier, 64) == r.namedTextures[i].identifier {
			return &r.namedTextures[i]
		}
	}
	return nil
}

func (r *Renderer) loadTexture(identifier string, width, height int, data []byte, mode int, bpp int) int {
	var scaledWidth, scaledHeight int

	scaleDimensions(width, height, &scaledWidth, &scaledHeight, mode)

	var glt *namedTexture
	var crc uint32
	if identifier != "" {
		crc = uint32(checksum.CRC(data[:width*height*bpp]))
		glt = r.findTexture(identifier)
		if glt != nil {
			if glt.width == width && glt.height == height &&
				glt.scaledWidth == scaledWidth && glt.scaledHeight == scaledHeight &&
				glt.crc == crc && glt.bpp == bpp &&
				(glt.mode&^(texComplain|texNoScale)) == (mode&^(texComplain|texNoScale)) {
				r.bind(glt.texNum)
				return glt.texNum
			}
			// same name, different content: re-upload into the same slot
		}
	}

	if glt == nil {
		if r.numNamedTextures >= maxNamedTextures {
			// cache only dedups re-uploads, dropping it costs re-upload not correctness
			console.Printf("Texture name cache full, resetting\n")
			r.numNamedTextures = 0
		}
		glt = &r.namedTextures[r.numNamedTextures]
		r.numNamedTextures++
		*glt = namedTexture{}
		glt.identifier = qtext.Truncate(identifier, 64)
		glt.texNum = r.nextTexNum
		r.nextTexNum++
	}

	glt.width = width
	glt.height = height
	glt.scaledWidth = scaledWidth
	glt.scaledHeight = scaledHeight
	glt.mode = mode
	glt.crc = crc
	glt.bpp = bpp

	r.bind(glt.texNum)
	if bpp == 1 {
		r.upload8(data, width, height, mode)
	} else if bpp == 4 {
		r.upload32(data, width, height, mode)
	} else {
		sys.Fatalf("render: texture with %d bytes per pixel", bpp)
	}

	return glt.texNum
}

// imageLoaded reports whether an image loader succeeded and tells the
// developer why not, unless there is just no such file.
func imageLoaded(err error) bool {
	if err == nil {
		return true
	}
	if !errors.Is(err, os.ErrNotExist) {
		console.DPrintf("%v\n", err)
	}
	return false
}

func loadImagePixels(filename string, matchWidth, matchHeight, mode int) (pixels []byte, width, height int) {
	baseName := []byte(qtext.TruncateStripExt(filename, qtext.MaxQPath))
	for i := range baseName {
		if baseName[i] == '*' {
			baseName[i] = '#'
		}
	}

	name := qtext.Truncate(string(baseName)+".tga", qtext.MaxQPath)
	pixels, width, height, err := image.LoadTGA(name, matchWidth, matchHeight)
	if imageLoaded(err) {
		return pixels, width, height
	}

	name = qtext.Truncate(string(baseName)+".png", qtext.MaxQPath)
	pixels, width, height, err = image.LoadPNG(name, matchWidth, matchHeight)
	if imageLoaded(err) {
		return pixels, width, height
	}

	if mode&texComplain != 0 {
		console.Printf("Couldn't load %s image\n", qtext.FileName(filename))
	}

	return nil, 0, 0
}

func (r *Renderer) loadTexturePixels(data []byte, identifier string, width, height int, mode int) int {
	imageSize := width * height

	if mode&texLuma == 0 && r.Gamma != 1 {
		for i := range imageSize {
			data[4*i+0] = r.gammaTable[data[4*i+0]]
			data[4*i+1] = r.gammaTable[data[4*i+1]]
			data[4*i+2] = r.gammaTable[data[4*i+2]]
		}
	}

	if mode&texAlpha != 0 {
		mode &^= texAlpha
		for j := range imageSize {
			if data[4*j+3] < 255 {
				mode |= texAlpha
				break
			}
		}
	}

	return r.loadTexture(identifier, width, height, data, mode, 4)
}

func (r *Renderer) loadTextureImage(filename, identifier string, matchWidth, matchHeight, mode int) int {
	if identifier == "" {
		identifier = filename
	}

	pixels, w, h := loadImagePixels(filename, matchWidth, matchHeight, mode)
	if pixels == nil {
		return 0
	}

	return r.loadTexturePixels(pixels, identifier, w, h, mode)
}

func (r *Renderer) loadCharsetImage(filename, identifier string) int {
	pixels, w, h := loadImagePixels(filename, 0, 0, 0)
	if pixels == nil {
		return 0
	}

	if w >= 32768 || h >= 32768 || w*h >= (1<<28) {
		return 0
	}

	if identifier == "" {
		identifier = filename
	}

	imageSize := w * h

	// blank rows between character rows keep LINEAR from bleeding
	buf := make([]byte, imageSize*2*4)

	src := 0
	dest := 0
	for range 16 {
		copy(buf[dest:dest+imageSize>>2], pixels[src:src+imageSize>>2])
		src += imageSize >> 2
		dest += imageSize >> 1
	}

	return r.loadTexture(identifier, w, h*2, buf, texAlpha|texNoCompress, 4)
}

func registerTextures() {
	cvar.SetGroup(cvar.GroupTextures)
	cvar.Register(&picMip)
	cvar.Register(&lerpImages)
	cvar.Register(&textureMode)
	cvar.ResetGroup()
}

func (r *Renderer) initTextures() {
	r.numNamedTextures = 0
}

func (r *Renderer) shutdownTextures() {
	r.numNamedTextures = 0
}
