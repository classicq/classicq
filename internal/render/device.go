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
	"runtime"
	"unsafe"

	"github.com/classicq/classicq"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

// how a texture wants to be sampled
const (
	prefLinear     = 1
	prefClamp      = 2
	prefMipNearest = 4
	prefMipLinear  = 8
)

// 3D scene (recorded during RenderView, executed in endDeviceFrame)
type vertex struct {
	pos  [3]float32
	st   [2]float32
	lm   [2]float32
	rgba [4]uint8
}

const (
	pipeWorld                    = iota // tex * lightmap, opaque
	pipeWorldAlphaTest                  // fence/alpha chain
	pipeTex                             // tex * color, opaque (skybox, flat fills)
	pipeTexAlphaTestNoDepthWrite        // fullbright second pass
	pipeAddNoDepthWrite                 // luma pass, blend one/one
	pipeSky                             // two scrolling layers
	pipeDepthFill                       // skybox z fill, no color writes
	pipeWater                           // fs warp
	pipeTexBlend                        // alias models, alpha blend (opaque at a=255)
	pipeTexAlphaTest                    // sprites, depth write on
	pipeAliasFullbright                 // alias base + fullbright decal, 2 textures
	pipeTexBlendNoDepthWrite            // QMB lavasplash/blood3/bubble
	pipeAddAlphaNoDepthWrite            // QMB sparks/fire/smoke, srcalpha/one
	pipeInvSrcColorNoDepthWrite         // QMB blood1/blood2, zero/1-srccolor
	pipeModNoDepthWrite                 // caustics/detail decal, dstcolor/srccolor
	numPipes
)

const maxBatchParams = 8

type batch struct {
	pipe       int
	texNum     int             // main texture via texture table
	tex2       *sdl.GPUTexture // lightmap page or sky alpha layer, owned by caller
	vbuf       *sdl.GPUBuffer  // static vertex buffer the indices refer to
	firstIndex uint32
	numIndices uint32
	depthMin   float32 // viewport depth range, viewmodel squashes to 0..0.3
	depthMax   float32
	mvp        [16]float32
	params     [maxBatchParams]float32 // sky: origin xyz + speed1, speed2; water: cltime
}

const (
	maxIndices  = 1 << 20
	maxBatches  = 8192
	maxDynVerts = 65536
)

const maxUIVerts = 65536

type uiBatch struct {
	texNum    int
	alphaTest int
	firstVert uint32
	numVerts  uint32
	orthoW    float32
	orthoH    float32
}

type uiVertex struct {
	x, y float32
	u, v float32
	rgba [4]uint8
}

const uiBufferVerts = maxUIVerts

// The two passes of the CRT look, the phosphor mask and the bloom of the dots.
var (
	CRTPhosphor = cvar.Var{Name: "r_crt_phosphor", Default: "0"}
	CRTDotBloom = cvar.Var{Name: "r_crt_dotbloom", Default: "0"}
)
var framesInFlight = cvar.Var{Name: "vid_framesinflight", Default: "1", Flags: cvar.Archive}

const (
	uiVertexSize = uint32(unsafe.Sizeof(uiVertex{}))
	vertexSize   = uint32(unsafe.Sizeof(vertex{}))
)

// The blobs come from the embedded shaders/compiled; name is the file
// base, like "ui.vert".
func (r *Renderer) loadShader(stage sdl.GPUShaderStage, name string, numSamplers, numUniformBuffers uint32) *sdl.GPUShader {
	var ci sdl.GPUShaderCreateInfo
	formats := sdl.GetGPUShaderFormats(r.device)

	var ext, entry string
	if formats&sdl.GPU_SHADERFORMAT_SPIRV != 0 {
		ci.Format = sdl.GPU_SHADERFORMAT_SPIRV
		ext, entry = "spv", "main"
	} else if formats&sdl.GPU_SHADERFORMAT_DXIL != 0 {
		ci.Format = sdl.GPU_SHADERFORMAT_DXIL
		ext, entry = "dxil", "main"
	} else if formats&sdl.GPU_SHADERFORMAT_MSL != 0 {
		ci.Format = sdl.GPU_SHADERFORMAT_MSL
		ext, entry = "msl", "main0"
	} else {
		console.Printf("GPU: no supported shader format\n")
		return nil
	}

	code, err := classicq.Shaders.ReadFile("shaders/compiled/" + name + "." + ext)
	if err != nil || len(code) == 0 {
		console.Printf("GPU: shader %s.%s missing from the build\n", name, ext)
		return nil
	}
	entryPoint := append([]byte(entry), 0)

	ci.Code = &code[0]
	ci.CodeSize = uintptr(len(code))
	ci.Entrypoint = &entryPoint[0]
	ci.Stage = stage
	ci.NumSamplers = numSamplers
	ci.NumUniformBuffers = numUniformBuffers

	shader := sdl.CreateGPUShader(r.device, &ci)
	runtime.KeepAlive(code)
	runtime.KeepAlive(entryPoint)
	return shader
}

func (r *Renderer) makeUIPipeline(vs, fs *sdl.GPUShader) *sdl.GPUGraphicsPipeline {
	var ci sdl.GPUGraphicsPipelineCreateInfo
	var vbd sdl.GPUVertexBufferDescription
	var attrs [3]sdl.GPUVertexAttribute
	var ct sdl.GPUColorTargetDescription

	vbd.Slot = 0
	vbd.Pitch = uiVertexSize
	vbd.InputRate = sdl.GPU_VERTEXINPUTRATE_VERTEX

	attrs[0].Location = 0
	attrs[0].Format = sdl.GPU_VERTEXELEMENTFORMAT_FLOAT2
	attrs[0].Offset = 0
	attrs[1].Location = 1
	attrs[1].Format = sdl.GPU_VERTEXELEMENTFORMAT_FLOAT2
	attrs[1].Offset = 8
	attrs[2].Location = 2
	attrs[2].Format = sdl.GPU_VERTEXELEMENTFORMAT_UBYTE4_NORM
	attrs[2].Offset = 16

	ct.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	ct.BlendState.EnableBlend = true
	ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
	ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
	ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_SRC_ALPHA
	ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA
	ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
	ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA

	ci.VertexShader = vs
	ci.FragmentShader = fs
	ci.VertexInputState.VertexBufferDescriptions = &vbd
	ci.VertexInputState.NumVertexBuffers = 1
	ci.VertexInputState.VertexAttributes = &attrs[0]
	ci.VertexInputState.NumVertexAttributes = 3
	ci.PrimitiveType = sdl.GPU_PRIMITIVETYPE_TRIANGLELIST
	ci.RasterizerState.CullMode = sdl.GPU_CULLMODE_NONE
	ci.RasterizerState.FillMode = sdl.GPU_FILLMODE_FILL
	ci.TargetInfo.ColorTargetDescriptions = &ct
	ci.TargetInfo.NumColorTargets = 1
	ci.TargetInfo.DepthStencilFormat = r.sceneDepthFormat
	ci.TargetInfo.HasDepthStencilTarget = true

	p := sdl.CreateGPUGraphicsPipeline(r.device, &ci)
	runtime.KeepAlive(&vbd)
	runtime.KeepAlive(&attrs)
	runtime.KeepAlive(&ct)
	return p
}

func (r *Renderer) makePostPipeline(vs, fs *sdl.GPUShader, format sdl.GPUTextureFormat) *sdl.GPUGraphicsPipeline {
	var ci sdl.GPUGraphicsPipelineCreateInfo
	var ct sdl.GPUColorTargetDescription

	ct.Format = format

	ci.VertexShader = vs
	ci.FragmentShader = fs
	ci.PrimitiveType = sdl.GPU_PRIMITIVETYPE_TRIANGLELIST
	ci.RasterizerState.CullMode = sdl.GPU_CULLMODE_NONE
	ci.RasterizerState.FillMode = sdl.GPU_FILLMODE_FILL
	ci.TargetInfo.ColorTargetDescriptions = &ct
	ci.TargetInfo.NumColorTargets = 1

	p := sdl.CreateGPUGraphicsPipeline(r.device, &ci)
	runtime.KeepAlive(&ct)
	return p
}

const (
	blendNone = iota
	blendAdd
	blendAlpha
	blendAddAlpha
	blendInvSrcColor
	blendMod
)

func (r *Renderer) makeScenePipeline(vs, fs *sdl.GPUShader, blendMode, depthWrite, colorWrite int) *sdl.GPUGraphicsPipeline {
	var ci sdl.GPUGraphicsPipelineCreateInfo
	var vbd sdl.GPUVertexBufferDescription
	var attrs [4]sdl.GPUVertexAttribute
	var ct sdl.GPUColorTargetDescription

	vbd.Slot = 0
	vbd.Pitch = vertexSize
	vbd.InputRate = sdl.GPU_VERTEXINPUTRATE_VERTEX

	attrs[0].Location = 0
	attrs[0].Format = sdl.GPU_VERTEXELEMENTFORMAT_FLOAT3
	attrs[0].Offset = 0
	attrs[1].Location = 1
	attrs[1].Format = sdl.GPU_VERTEXELEMENTFORMAT_FLOAT2
	attrs[1].Offset = 12
	attrs[2].Location = 2
	attrs[2].Format = sdl.GPU_VERTEXELEMENTFORMAT_FLOAT2
	attrs[2].Offset = 20
	attrs[3].Location = 3
	attrs[3].Format = sdl.GPU_VERTEXELEMENTFORMAT_UBYTE4_NORM
	attrs[3].Offset = 28

	ct.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	if blendMode == blendAdd {
		ct.BlendState.EnableBlend = true
		ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE
		ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE
		ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
		ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
	} else if blendMode == blendAlpha {
		ct.BlendState.EnableBlend = true
		ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_SRC_ALPHA
		ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA
		ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
		ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA
	} else if blendMode == blendAddAlpha {
		ct.BlendState.EnableBlend = true
		ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_SRC_ALPHA
		ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE
		ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_SRC_ALPHA
		ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
	} else if blendMode == blendInvSrcColor {
		ct.BlendState.EnableBlend = true
		ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_ZERO
		ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_ONE_MINUS_SRC_COLOR
		ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ZERO
		ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
	} else if blendMode == blendMod {
		// dst*src*2, caustics and detail decals
		ct.BlendState.EnableBlend = true
		ct.BlendState.ColorBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.AlphaBlendOp = sdl.GPU_BLENDOP_ADD
		ct.BlendState.SrcColorBlendfactor = sdl.GPU_BLENDFACTOR_DST_COLOR
		ct.BlendState.DstColorBlendfactor = sdl.GPU_BLENDFACTOR_SRC_COLOR
		ct.BlendState.SrcAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ZERO
		ct.BlendState.DstAlphaBlendfactor = sdl.GPU_BLENDFACTOR_ONE
	}
	if colorWrite == 0 {
		ct.BlendState.EnableColorWriteMask = true // mask defaults to 0
	}

	ci.VertexShader = vs
	ci.FragmentShader = fs
	ci.VertexInputState.VertexBufferDescriptions = &vbd
	ci.VertexInputState.NumVertexBuffers = 1
	ci.VertexInputState.VertexAttributes = &attrs[0]
	ci.VertexInputState.NumVertexAttributes = 4
	ci.PrimitiveType = sdl.GPU_PRIMITIVETYPE_TRIANGLELIST
	ci.RasterizerState.CullMode = sdl.GPU_CULLMODE_FRONT
	ci.RasterizerState.FrontFace = sdl.GPU_FRONTFACE_COUNTER_CLOCKWISE
	ci.RasterizerState.FillMode = sdl.GPU_FILLMODE_FILL
	ci.DepthStencilState.EnableDepthTest = true
	ci.DepthStencilState.EnableDepthWrite = depthWrite != 0
	ci.DepthStencilState.CompareOp = sdl.GPU_COMPAREOP_LESS_OR_EQUAL
	ci.TargetInfo.ColorTargetDescriptions = &ct
	ci.TargetInfo.NumColorTargets = 1
	ci.TargetInfo.DepthStencilFormat = r.sceneDepthFormat
	ci.TargetInfo.HasDepthStencilTarget = true

	p := sdl.CreateGPUGraphicsPipeline(r.device, &ci)
	runtime.KeepAlive(&vbd)
	runtime.KeepAlive(&attrs)
	runtime.KeepAlive(&ct)
	return p
}

func (r *Renderer) makeSampler(filter sdl.GPUFilter, address sdl.GPUSamplerAddressMode) *sdl.GPUSampler {
	var ci sdl.GPUSamplerCreateInfo

	ci.MinFilter = filter
	ci.MagFilter = filter
	if filter == sdl.GPU_FILTER_LINEAR {
		ci.MipmapMode = sdl.GPU_SAMPLERMIPMAPMODE_LINEAR
	} else {
		ci.MipmapMode = sdl.GPU_SAMPLERMIPMAPMODE_NEAREST
	}
	ci.AddressModeU = address
	ci.AddressModeV = address
	ci.AddressModeW = address
	ci.MaxLod = 1000.0

	return sdl.CreateGPUSampler(r.device, &ci)
}

// gl_texturemode semantics: no mipmap suffix locks sampling to the base level
func (r *Renderer) makeTexSampler(prefs int) *sdl.GPUSampler {
	var ci sdl.GPUSamplerCreateInfo

	if prefs&prefLinear != 0 {
		ci.MinFilter = sdl.GPU_FILTER_LINEAR
	} else {
		ci.MinFilter = sdl.GPU_FILTER_NEAREST
	}
	ci.MagFilter = ci.MinFilter
	if prefs&prefMipLinear != 0 {
		ci.MipmapMode = sdl.GPU_SAMPLERMIPMAPMODE_LINEAR
	} else {
		ci.MipmapMode = sdl.GPU_SAMPLERMIPMAPMODE_NEAREST
	}
	if prefs&(prefMipNearest|prefMipLinear) != 0 {
		ci.MaxLod = 1000.0
	} else {
		ci.MaxLod = 0.0
	}
	if prefs&prefClamp != 0 {
		ci.AddressModeU = sdl.GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE
	} else {
		ci.AddressModeU = sdl.GPU_SAMPLERADDRESSMODE_REPEAT
	}
	ci.AddressModeV = ci.AddressModeU
	ci.AddressModeW = ci.AddressModeU

	return sdl.CreateGPUSampler(r.device, &ci)
}

func texSamplerIndex(prefs int) int {
	mip := 0
	if prefs&prefMipNearest != 0 {
		mip = 1
	} else if prefs&prefMipLinear != 0 {
		mip = 2
	}

	linear := 0
	if prefs&prefLinear != 0 {
		linear = 6
	}
	return linear + mip*2 + qmath.Btoi(prefs&prefClamp != 0)
}

func (r *Renderer) createPipelines() int {
	uiVS := r.loadShader(sdl.GPU_SHADERSTAGE_VERTEX, "ui.vert", 0, 1)
	uiFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "ui.frag", 1, 0)
	uiAlphaTestFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "ui_alphatest.frag", 1, 0)
	postVS := r.loadShader(sdl.GPU_SHADERSTAGE_VERTEX, "post.vert", 0, 0)
	postFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "post.frag", 1, 1)
	worldVS := r.loadShader(sdl.GPU_SHADERSTAGE_VERTEX, "world.vert", 0, 1)
	worldFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "world.frag", 2, 0)
	worldAlphaTestFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "world_alphatest.frag", 2, 0)
	sceneFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "scene.frag", 1, 0)
	sceneAlphaTestFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "scene_alphatest.frag", 1, 0)
	skyVS := r.loadShader(sdl.GPU_SHADERSTAGE_VERTEX, "sky.vert", 0, 1)
	skyFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "sky.frag", 2, 0)
	waterFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "water.frag", 1, 1)
	aliasFullbrightFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "alias_fb.frag", 2, 0)
	modFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "mod.frag", 1, 0)
	crtBloomFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "crt_bloom.frag", 1, 1)
	crtPhosphorFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "crt_phosphor.frag", 1, 1)

	if uiVS == nil || uiFS == nil || uiAlphaTestFS == nil || postVS == nil || postFS == nil ||
		worldVS == nil || worldFS == nil || worldAlphaTestFS == nil || sceneFS == nil || sceneAlphaTestFS == nil ||
		skyVS == nil || skyFS == nil || waterFS == nil || aliasFullbrightFS == nil || modFS == nil ||
		crtBloomFS == nil || crtPhosphorFS == nil {
		console.Printf("GPU: shader creation failed: %s\n", sdl.GetError())
		return 0
	}

	r.uiPipe = r.makeUIPipeline(uiVS, uiFS)
	r.uiAlphaTestPipe = r.makeUIPipeline(uiVS, uiAlphaTestFS)
	r.postPipe = r.makePostPipeline(postVS, postFS, r.swapchainFormat)
	r.crtBloomPipe = r.makePostPipeline(postVS, crtBloomFS, sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM)
	r.crtPhosphorPipe = r.makePostPipeline(postVS, crtPhosphorFS, sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM)

	r.scenePipes[pipeWorld] = r.makeScenePipeline(worldVS, worldFS, 0, 1, 1)
	r.scenePipes[pipeWorldAlphaTest] = r.makeScenePipeline(worldVS, worldAlphaTestFS, 0, 1, 1)
	r.scenePipes[pipeTex] = r.makeScenePipeline(worldVS, sceneFS, 0, 1, 1)
	r.scenePipes[pipeTexAlphaTestNoDepthWrite] = r.makeScenePipeline(worldVS, sceneAlphaTestFS, 0, 0, 1)
	r.scenePipes[pipeAddNoDepthWrite] = r.makeScenePipeline(worldVS, sceneFS, blendAdd, 0, 1)
	r.scenePipes[pipeSky] = r.makeScenePipeline(skyVS, skyFS, 0, 1, 1)
	r.scenePipes[pipeDepthFill] = r.makeScenePipeline(worldVS, sceneFS, 0, 1, 0)
	r.scenePipes[pipeWater] = r.makeScenePipeline(worldVS, waterFS, 0, 1, 1)
	r.scenePipes[pipeTexBlend] = r.makeScenePipeline(worldVS, sceneFS, blendAlpha, 1, 1)
	r.scenePipes[pipeTexAlphaTest] = r.makeScenePipeline(worldVS, sceneAlphaTestFS, 0, 1, 1)
	r.scenePipes[pipeAliasFullbright] = r.makeScenePipeline(worldVS, aliasFullbrightFS, blendAlpha, 1, 1)
	r.scenePipes[pipeTexBlendNoDepthWrite] = r.makeScenePipeline(worldVS, sceneFS, blendAlpha, 0, 1)
	r.scenePipes[pipeAddAlphaNoDepthWrite] = r.makeScenePipeline(worldVS, sceneFS, blendAddAlpha, 0, 1)
	r.scenePipes[pipeInvSrcColorNoDepthWrite] = r.makeScenePipeline(worldVS, sceneFS, blendInvSrcColor, 0, 1)
	r.scenePipes[pipeModNoDepthWrite] = r.makeScenePipeline(worldVS, modFS, blendMod, 0, 1)

	for _, s := range []*sdl.GPUShader{uiVS, uiFS, uiAlphaTestFS, postVS, postFS, worldVS, worldFS, worldAlphaTestFS,
		sceneFS, sceneAlphaTestFS, skyVS, skyFS, waterFS, aliasFullbrightFS, modFS, crtBloomFS, crtPhosphorFS} {
		sdl.ReleaseGPUShader(r.device, s)
	}

	ok := r.uiPipe != nil && r.uiAlphaTestPipe != nil && r.postPipe != nil && r.crtBloomPipe != nil && r.crtPhosphorPipe != nil
	if !ok {
		console.Printf("GPU: ui/post pipeline creation failed\n")
	}
	for i := range numPipes {
		if r.scenePipes[i] == nil {
			console.Printf("GPU: scene pipeline %d creation failed\n", i)
			ok = false
		}
	}

	if !ok {
		console.Printf("GPU: pipeline creation failed: %s\n", sdl.GetError())
		return 0
	}

	return 1
}

func (r *Renderer) destroySceneTargets() {
	if r.sceneColor != nil {
		sdl.ReleaseGPUTexture(r.device, r.sceneColor)
		r.sceneColor = nil
	}
	if r.sceneDepth != nil {
		sdl.ReleaseGPUTexture(r.device, r.sceneDepth)
		r.sceneDepth = nil
	}
	for i := range 2 {
		if r.crtTex[i] != nil {
			sdl.ReleaseGPUTexture(r.device, r.crtTex[i])
			r.crtTex[i] = nil
		}
	}
	r.sceneWidth = 0
	r.sceneHeight = 0
}

func (r *Renderer) createSceneTargets(width, height uint32) int {
	var info sdl.GPUTextureCreateInfo

	r.destroySceneTargets()

	info.Type = sdl.GPU_TEXTURETYPE_2D
	info.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	info.Usage = sdl.GPU_TEXTUREUSAGE_COLOR_TARGET | sdl.GPU_TEXTUREUSAGE_SAMPLER
	info.Width = width
	info.Height = height
	info.LayerCountOrDepth = 1
	info.NumLevels = 1
	info.SampleCount = sdl.GPU_SAMPLECOUNT_1

	r.sceneColor = sdl.CreateGPUTexture(r.device, &info)
	if r.sceneColor == nil {
		console.Printf("GPU: scene color target failed: %s\n", sdl.GetError())
		return 0
	}

	info.Format = r.sceneDepthFormat
	info.Usage = sdl.GPU_TEXTUREUSAGE_DEPTH_STENCIL_TARGET

	r.sceneDepth = sdl.CreateGPUTexture(r.device, &info)
	if r.sceneDepth == nil {
		console.Printf("GPU: scene depth target failed: %s\n", sdl.GetError())
		r.destroySceneTargets()
		return 0
	}

	r.sceneWidth = width
	r.sceneHeight = height
	return 1
}

var vsync = cvar.Var{Name: "vid_vsync", Default: "0", Flags: cvar.Archive}

func (r *Renderer) onVsync(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))
	r.setVsync(int(v.Float()))
	return false
}

// RegisterVsync registers vid_vsync.
func (r *Renderer) RegisterVsync() {
	vsync.OnChange = r.onVsync
	cvar.Register(&vsync)
}

func (r *Renderer) setVsync(vsync int) {
	mode := sdl.GPU_PRESENTMODE_VSYNC

	if r.device == nil || r.deviceWindow == nil {
		return
	}

	if vsync == 0 && sdl.WindowSupportsGPUPresentMode(r.device, r.deviceWindow, sdl.GPU_PRESENTMODE_IMMEDIATE) {
		mode = sdl.GPU_PRESENTMODE_IMMEDIATE
	} else if vsync == -1 && sdl.WindowSupportsGPUPresentMode(r.device, r.deviceWindow, sdl.GPU_PRESENTMODE_MAILBOX) {
		mode = sdl.GPU_PRESENTMODE_MAILBOX
	}

	sdl.SetGPUSwapchainParameters(r.device, r.deviceWindow, sdl.GPU_SWAPCHAINCOMPOSITION_SDR, mode)
}

// post pipeline targets the swapchain format, which can change with the window
func (r *Renderer) rebuildPostPipeline() int {
	if r.postPipe != nil {
		sdl.ReleaseGPUGraphicsPipeline(r.device, r.postPipe)
	}

	postVS := r.loadShader(sdl.GPU_SHADERSTAGE_VERTEX, "post.vert", 0, 0)
	postFS := r.loadShader(sdl.GPU_SHADERSTAGE_FRAGMENT, "post.frag", 1, 1)
	if postVS != nil && postFS != nil {
		r.postPipe = r.makePostPipeline(postVS, postFS, r.swapchainFormat)
	} else {
		r.postPipe = nil
	}
	if postVS != nil {
		sdl.ReleaseGPUShader(r.device, postVS)
	}
	if postFS != nil {
		sdl.ReleaseGPUShader(r.device, postFS)
	}

	return qmath.Btoi(r.postPipe != nil)
}

// device, pipelines and shared buffers live for the whole process;
// vid_restart only cycles the window, the swapchain and the texture table
func (r *Renderer) initDevice(window *sdl.Window, vsync int) int {
	var bci sdl.GPUBufferCreateInfo
	var tci sdl.GPUTransferBufferCreateInfo
	created := false

	if r.device == nil {
		r.device = sdl.CreateGPUDevice(
			sdl.GPU_SHADERFORMAT_SPIRV|sdl.GPU_SHADERFORMAT_DXIL|sdl.GPU_SHADERFORMAT_MSL,
			sys.Param("-gpudebug") != 0,
			nil)
		if r.device == nil {
			console.Printf("SDL_CreateGPUDevice failed: %s\n", sdl.GetError())
			return 0
		}
		created = true
	}

	if !sdl.ClaimWindowForGPUDevice(r.device, window) {
		console.Printf("SDL_ClaimWindowForGPUDevice failed: %s\n", sdl.GetError())
		if created {
			r.shutdownDeviceAll()
		}
		return 0
	}

	r.deviceWindow = window
	newFormat := sdl.GetGPUSwapchainTextureFormat(r.device, r.deviceWindow)

	if created {
		r.swapchainFormat = newFormat

		if sdl.GPUTextureSupportsFormat(r.device, sdl.GPU_TEXTUREFORMAT_D24_UNORM,
			sdl.GPU_TEXTURETYPE_2D, sdl.GPU_TEXTUREUSAGE_DEPTH_STENCIL_TARGET) {
			r.sceneDepthFormat = sdl.GPU_TEXTUREFORMAT_D24_UNORM
		} else {
			r.sceneDepthFormat = sdl.GPU_TEXTUREFORMAT_D32_FLOAT
		}

		r.nearestSampler = r.makeSampler(sdl.GPU_FILTER_NEAREST, sdl.GPU_SAMPLERADDRESSMODE_REPEAT)
		r.linearSampler = r.makeSampler(sdl.GPU_FILTER_LINEAR, sdl.GPU_SAMPLERADDRESSMODE_REPEAT)
		r.nearestClampSampler = r.makeSampler(sdl.GPU_FILTER_NEAREST, sdl.GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE)
		r.linearClampSampler = r.makeSampler(sdl.GPU_FILTER_LINEAR, sdl.GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE)

		{
			ok := true
			for p := range 16 {
				if p&prefMipNearest != 0 && p&prefMipLinear != 0 {
					continue
				}
				r.texSamplers[texSamplerIndex(p)] = r.makeTexSampler(p)
				if r.texSamplers[texSamplerIndex(p)] == nil {
					ok = false
				}
			}
			if !ok {
				console.Printf("GPU: sampler creation failed: %s\n", sdl.GetError())
				r.shutdownDeviceAll()
				return 0
			}
		}

		bci = sdl.GPUBufferCreateInfo{}
		bci.Usage = sdl.GPU_BUFFERUSAGE_VERTEX
		bci.Size = uiBufferVerts * uiVertexSize
		r.uiVertexBuffer = sdl.CreateGPUBuffer(r.device, &bci)

		tci = sdl.GPUTransferBufferCreateInfo{}
		tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
		tci.Size = uiBufferVerts * uiVertexSize
		r.uiVertexTransfer = sdl.CreateGPUTransferBuffer(r.device, &tci)

		bci = sdl.GPUBufferCreateInfo{}
		bci.Usage = sdl.GPU_BUFFERUSAGE_INDEX
		bci.Size = maxIndices * 4
		r.indexBuffer = sdl.CreateGPUBuffer(r.device, &bci)

		tci = sdl.GPUTransferBufferCreateInfo{}
		tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
		tci.Size = maxIndices * 4
		r.indexTransfer = sdl.CreateGPUTransferBuffer(r.device, &tci)

		bci = sdl.GPUBufferCreateInfo{}
		bci.Usage = sdl.GPU_BUFFERUSAGE_VERTEX
		bci.Size = maxDynVerts * vertexSize
		r.dynVertexBuffer = sdl.CreateGPUBuffer(r.device, &bci)

		tci = sdl.GPUTransferBufferCreateInfo{}
		tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
		tci.Size = maxDynVerts * vertexSize
		r.dynVertexTransfer = sdl.CreateGPUTransferBuffer(r.device, &tci)

		if r.indexBuffer == nil || r.indexTransfer == nil || r.dynVertexBuffer == nil || r.dynVertexTransfer == nil ||
			r.nearestSampler == nil || r.linearSampler == nil || r.nearestClampSampler == nil || r.linearClampSampler == nil ||
			r.uiVertexBuffer == nil || r.uiVertexTransfer == nil {
			console.Printf("GPU: resource creation failed: %s\n", sdl.GetError())
			r.shutdownDeviceAll()
			return 0
		}

		if r.createPipelines() == 0 {
			r.shutdownDeviceAll()
			return 0
		}

		console.Printf("GPU driver: %s\n", sdl.GetGPUDeviceDriver(r.device))
	} else if newFormat != r.swapchainFormat {
		r.swapchainFormat = newFormat
		if r.rebuildPostPipeline() == 0 {
			console.Printf("GPU: post pipeline rebuild failed: %s\n", sdl.GetError())
			return 0
		}
	}

	{
		frames := min(max(int(framesInFlight.Float()), 1), 3)
		sdl.SetGPUAllowedFramesInFlight(r.device, uint32(frames))
	}

	r.initTextureTable()
	r.setVsync(vsync)

	return 1
}

// releases everything tied to the current window, keeps the device alive
func (r *Renderer) shutdownDevice() {
	if r.device == nil {
		return
	}

	if r.frameCmd != nil {
		sdl.SubmitGPUCommandBuffer(r.frameCmd)
		r.frameCmd = nil
	}

	sdl.WaitForGPUIdle(r.device)

	r.shutdownTextureTable()

	if r.readbackBuffer != nil {
		sdl.ReleaseGPUTransferBuffer(r.device, r.readbackBuffer)
		r.readbackBuffer = nil
		r.readbackSize = 0
	}
	r.destroySceneTargets()

	if r.deviceWindow != nil {
		sdl.ReleaseWindowFromGPUDevice(r.device, r.deviceWindow)
		r.deviceWindow = nil
	}
}

func (r *Renderer) shutdownDeviceAll() {
	if r.device == nil {
		return
	}

	r.shutdownDevice()

	for _, p := range []*sdl.GPUGraphicsPipeline{r.uiPipe, r.uiAlphaTestPipe, r.postPipe, r.crtBloomPipe, r.crtPhosphorPipe} {
		if p != nil {
			sdl.ReleaseGPUGraphicsPipeline(r.device, p)
		}
	}
	r.uiPipe, r.uiAlphaTestPipe, r.postPipe, r.crtBloomPipe, r.crtPhosphorPipe = nil, nil, nil, nil, nil

	for i := range numPipes {
		if r.scenePipes[i] != nil {
			sdl.ReleaseGPUGraphicsPipeline(r.device, r.scenePipes[i])
		}
		r.scenePipes[i] = nil
	}

	if r.indexBuffer != nil {
		sdl.ReleaseGPUBuffer(r.device, r.indexBuffer)
	}
	if r.indexTransfer != nil {
		sdl.ReleaseGPUTransferBuffer(r.device, r.indexTransfer)
	}
	r.indexBuffer = nil
	r.indexTransfer = nil
	if r.dynVertexBuffer != nil {
		sdl.ReleaseGPUBuffer(r.device, r.dynVertexBuffer)
	}
	if r.dynVertexTransfer != nil {
		sdl.ReleaseGPUTransferBuffer(r.device, r.dynVertexTransfer)
	}
	r.dynVertexBuffer = nil
	r.dynVertexTransfer = nil
	r.sceneUploader = nil

	for _, s := range []*sdl.GPUSampler{r.nearestSampler, r.linearSampler, r.nearestClampSampler, r.linearClampSampler} {
		if s != nil {
			sdl.ReleaseGPUSampler(r.device, s)
		}
	}
	r.nearestSampler, r.linearSampler, r.nearestClampSampler, r.linearClampSampler = nil, nil, nil, nil

	for i := range 12 {
		if r.texSamplers[i] != nil {
			sdl.ReleaseGPUSampler(r.device, r.texSamplers[i])
		}
		r.texSamplers[i] = nil
	}

	if r.uiVertexBuffer != nil {
		sdl.ReleaseGPUBuffer(r.device, r.uiVertexBuffer)
	}
	if r.uiVertexTransfer != nil {
		sdl.ReleaseGPUTransferBuffer(r.device, r.uiVertexTransfer)
	}
	r.uiVertexBuffer = nil
	r.uiVertexTransfer = nil

	sdl.DestroyGPUDevice(r.device)
	r.device = nil
}

func (r *Renderer) beginDeviceFrame(width, height uint32) {
	if r.device == nil || r.frameCmd != nil {
		return
	}

	if width == 0 || height == 0 {
		return
	}

	if width != r.sceneWidth || height != r.sceneHeight {
		sdl.WaitForGPUIdle(r.device)
		if r.createSceneTargets(width, height) == 0 {
			return
		}
	}

	r.frameCmd = sdl.AcquireGPUCommandBuffer(r.device)
	if r.frameCmd == nil {
		console.Printf("GPU: command buffer acquire failed: %s\n", sdl.GetError())
		return
	}

	r.resetUI()
	r.resetBatches()
}

// SetPost sets the gamma, the contrast and the screen blend of the pass that
// puts the scene on the screen.
func (r *Renderer) SetPost(gamma, contrast float32, blend []float32) {
	r.postGamma = gamma
	r.postContrast = contrast
	if blend != nil {
		copy(r.postBlend[:], blend[:4])
	}
}

func (r *Renderer) trackUpload(bytes uint32) {
	r.uploadInFlight += bytes
	if r.uploadInFlight >= (32<<20) && r.device != nil {
		sdl.WaitForGPUIdle(r.device)
		r.uploadInFlight = 0
	}
}

func (r *Renderer) samplerForPrefs(prefs int) *sdl.GPUSampler {
	s := r.texSamplers[texSamplerIndex(prefs)]

	if s != nil {
		return s
	}
	if prefs&prefLinear != 0 {
		if prefs&prefClamp != 0 {
			return r.linearClampSampler
		}
		return r.linearSampler
	}
	if prefs&prefClamp != 0 {
		return r.nearestClampSampler
	}
	return r.nearestSampler
}

func (r *Renderer) createVertexBuffer(verts []vertex) *sdl.GPUBuffer {
	var bci sdl.GPUBufferCreateInfo
	var tci sdl.GPUTransferBufferCreateInfo
	var src sdl.GPUTransferBufferLocation
	var dst sdl.GPUBufferRegion

	count := uint32(len(verts))
	if r.device == nil || verts == nil || count == 0 {
		return nil
	}

	bci.Usage = sdl.GPU_BUFFERUSAGE_VERTEX
	bci.Size = count * vertexSize
	buf := sdl.CreateGPUBuffer(r.device, &bci)
	if buf == nil {
		return nil
	}

	tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
	tci.Size = bci.Size
	tbuf := sdl.CreateGPUTransferBuffer(r.device, &tci)
	if tbuf == nil {
		sdl.ReleaseGPUBuffer(r.device, buf)
		return nil
	}

	mapped := sdl.MapGPUTransferBuffer(r.device, tbuf, false)
	if mapped != nil {
		copy(unsafe.Slice((*vertex)(mapped), count), verts)
		sdl.UnmapGPUTransferBuffer(r.device, tbuf)
	}

	cmdBuf := sdl.AcquireGPUCommandBuffer(r.device)
	if cmdBuf != nil {
		copyPass := sdl.BeginGPUCopyPass(cmdBuf)
		src.TransferBuffer = tbuf
		dst.Buffer = buf
		dst.Size = bci.Size
		sdl.UploadToGPUBuffer(copyPass, &src, &dst, false)
		sdl.EndGPUCopyPass(copyPass)
		sdl.SubmitGPUCommandBuffer(cmdBuf)
	}

	sdl.ReleaseGPUTransferBuffer(r.device, tbuf)
	r.trackUpload(bci.Size)
	return buf
}

func (r *Renderer) releaseBuffer(buf *sdl.GPUBuffer) {
	if r.device != nil && buf != nil {
		sdl.WaitForGPUIdle(r.device)
		sdl.ReleaseGPUBuffer(r.device, buf)
	}
}

func (r *Renderer) createDynamicTexture(width, height uint32) *sdl.GPUTexture {
	var ci sdl.GPUTextureCreateInfo

	if r.device == nil {
		return nil
	}

	ci.Type = sdl.GPU_TEXTURETYPE_2D
	ci.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	ci.Usage = sdl.GPU_TEXTUREUSAGE_SAMPLER
	ci.Width = width
	ci.Height = height
	ci.LayerCountOrDepth = 1
	ci.NumLevels = 1
	ci.SampleCount = sdl.GPU_SAMPLECOUNT_1

	return sdl.CreateGPUTexture(r.device, &ci)
}

func (r *Renderer) releaseTexture(tex *sdl.GPUTexture) {
	if r.device != nil && tex != nil {
		sdl.WaitForGPUIdle(r.device)
		sdl.ReleaseGPUTexture(r.device, tex)
	}
}

func (r *Renderer) resetBatches() {
	r.numIndices = 0
	r.numBatches = 0
	r.numDynVerts = 0
	r.hasViewport = 0
	r.autoidValid = 0
}

// Returns the slice to fill, nil when the frame is full.
func (r *Renderer) allocIndices(count uint32, firstIndex *uint32) []uint32 {
	if r.numIndices+count > maxIndices {
		return nil
	}
	*firstIndex = r.numIndices
	r.numIndices += count
	return r.indices[*firstIndex : *firstIndex+count]
}

func (r *Renderer) allocVerts(count uint32, firstVert *uint32) []vertex {
	if r.numDynVerts+count > maxDynVerts {
		return nil
	}
	*firstVert = r.numDynVerts
	r.numDynVerts += count
	return r.dynVerts[*firstVert : *firstVert+count]
}

func (r *Renderer) dynamicVertexBuffer() *sdl.GPUBuffer {
	return r.dynVertexBuffer
}

func (r *Renderer) addBatch(pipe, texNum int, tex2 *sdl.GPUTexture, vbuf *sdl.GPUBuffer,
	firstIndex, numIndices uint32, mvp []float32) *batch {
	if r.numBatches >= maxBatches || numIndices == 0 {
		return nil
	}

	b := &r.batches[r.numBatches]
	r.numBatches++
	*b = batch{}
	b.pipe = pipe
	b.texNum = texNum
	b.tex2 = tex2
	b.vbuf = vbuf
	b.firstIndex = firstIndex
	b.numIndices = numIndices
	b.depthMin = 0.0
	b.depthMax = 1.0
	copy(b.mvp[:], mvp[:16])
	return b
}

func (r *Renderer) setViewport(x, y, w, h float32) {
	r.viewport[0] = x
	r.viewport[1] = y
	r.viewport[2] = w
	r.viewport[3] = h
	r.hasViewport = 1
}

func (r *Renderer) setSceneUploader(fn func(copy *sdl.GPUCopyPass)) {
	r.sceneUploader = fn
}

func (r *Renderer) setSceneMatrices(modelView, projection []float32, viewport []int) {
	copy(r.autoidModelView[:], modelView[:16])
	copy(r.autoidProjection[:], projection[:16])
	copy(r.autoidViewport[:], viewport[:4])
	r.autoidValid = 1
}

// scene render pass: clear + all recorded 2D batches
func (r *Renderer) recordScenePass() {
	var ct sdl.GPUColorTargetInfo
	var ds sdl.GPUDepthStencilTargetInfo

	verts := r.usedUIVerts()
	batches := r.usedUIBatches()
	numVerts := uint32(len(verts))
	numBatches := uint32(len(batches))

	if numVerts != 0 || r.numIndices != 0 || r.sceneUploader != nil {
		var src sdl.GPUTransferBufferLocation
		var dst sdl.GPUBufferRegion

		if numVerts != 0 {
			mapped := sdl.MapGPUTransferBuffer(r.device, r.uiVertexTransfer, true)
			if mapped != nil {
				copy(unsafe.Slice((*uiVertex)(mapped), numVerts), verts)
				sdl.UnmapGPUTransferBuffer(r.device, r.uiVertexTransfer)
			}
		}

		if r.numIndices != 0 {
			mapped := sdl.MapGPUTransferBuffer(r.device, r.indexTransfer, true)
			if mapped != nil {
				copy(unsafe.Slice((*uint32)(mapped), r.numIndices), r.indices[:r.numIndices])
				sdl.UnmapGPUTransferBuffer(r.device, r.indexTransfer)
			}
		}

		if r.numDynVerts != 0 {
			mapped := sdl.MapGPUTransferBuffer(r.device, r.dynVertexTransfer, true)
			if mapped != nil {
				copy(unsafe.Slice((*vertex)(mapped), r.numDynVerts), r.dynVerts[:r.numDynVerts])
				sdl.UnmapGPUTransferBuffer(r.device, r.dynVertexTransfer)
			}
		}

		copyPass := sdl.BeginGPUCopyPass(r.frameCmd)

		if numVerts != 0 {
			src = sdl.GPUTransferBufferLocation{TransferBuffer: r.uiVertexTransfer}
			dst = sdl.GPUBufferRegion{Buffer: r.uiVertexBuffer, Size: numVerts * uiVertexSize}
			sdl.UploadToGPUBuffer(copyPass, &src, &dst, true)
		}

		if r.numIndices != 0 {
			src = sdl.GPUTransferBufferLocation{TransferBuffer: r.indexTransfer}
			dst = sdl.GPUBufferRegion{Buffer: r.indexBuffer, Size: r.numIndices * 4}
			sdl.UploadToGPUBuffer(copyPass, &src, &dst, true)
		}

		if r.numDynVerts != 0 {
			src = sdl.GPUTransferBufferLocation{TransferBuffer: r.dynVertexTransfer}
			dst = sdl.GPUBufferRegion{Buffer: r.dynVertexBuffer, Size: r.numDynVerts * vertexSize}
			sdl.UploadToGPUBuffer(copyPass, &src, &dst, true)
		}

		if r.sceneUploader != nil {
			r.sceneUploader(copyPass)
		}

		sdl.EndGPUCopyPass(copyPass)
	}

	ct.Texture = r.sceneColor
	ct.ClearColor.A = 1.0
	ct.LoadOp = sdl.GPU_LOADOP_CLEAR
	ct.StoreOp = sdl.GPU_STOREOP_STORE
	ct.Cycle = true

	ds.Texture = r.sceneDepth
	ds.ClearDepth = 1.0
	ds.LoadOp = sdl.GPU_LOADOP_CLEAR
	ds.StoreOp = sdl.GPU_STOREOP_DONT_CARE
	ds.StencilLoadOp = sdl.GPU_LOADOP_DONT_CARE
	ds.StencilStoreOp = sdl.GPU_STOREOP_DONT_CARE
	ds.Cycle = true

	pass := sdl.BeginGPURenderPass(r.frameCmd, &ct, 1, &ds)
	if pass == nil {
		return
	}

	if r.numBatches != 0 {
		var ib sdl.GPUBufferBinding
		var boundVertexBuffer *sdl.GPUBuffer
		var curDepthMin, curDepthMax float32 = 0.0, 1.0

		if r.hasViewport != 0 {
			vp := sdl.GPUViewport{X: r.viewport[0], Y: r.viewport[1], W: r.viewport[2], H: r.viewport[3], MinDepth: 0.0, MaxDepth: 1.0}
			sdl.SetGPUViewport(pass, &vp)
		}

		ib.Buffer = r.indexBuffer
		sdl.BindGPUIndexBuffer(pass, &ib, sdl.GPU_INDEXELEMENTSIZE_32BIT)

		for i := uint32(0); i < r.numBatches; i++ {
			b := &r.batches[i]
			var tsb [2]sdl.GPUTextureSamplerBinding
			prefs := 0

			tex := r.lookupTexture(b.texNum, &prefs)
			if tex == nil || b.vbuf == nil {
				continue
			}

			if b.depthMin != curDepthMin || b.depthMax != curDepthMax {
				var vp sdl.GPUViewport
				if r.hasViewport != 0 {
					vp.X, vp.Y, vp.W, vp.H = r.viewport[0], r.viewport[1], r.viewport[2], r.viewport[3]
				} else {
					vp.X, vp.Y, vp.W, vp.H = 0.0, 0.0, float32(r.sceneWidth), float32(r.sceneHeight)
				}
				vp.MinDepth = b.depthMin
				vp.MaxDepth = b.depthMax
				sdl.SetGPUViewport(pass, &vp)
				curDepthMin = b.depthMin
				curDepthMax = b.depthMax
			}

			if b.vbuf != boundVertexBuffer {
				vb := sdl.GPUBufferBinding{Buffer: b.vbuf}
				sdl.BindGPUVertexBuffers(pass, 0, &vb, 1)
				boundVertexBuffer = b.vbuf
			}

			sdl.BindGPUGraphicsPipeline(pass, r.scenePipes[b.pipe])

			if b.pipe == pipeSky {
				var ubo struct {
					mvp    [16]float32
					params [8]float32
				}
				ubo.mvp = b.mvp
				ubo.params = b.params
				sdl.PushGPUVertexUniformData(r.frameCmd, 0, unsafe.Pointer(&ubo), uint32(unsafe.Sizeof(ubo)))
			} else {
				sdl.PushGPUVertexUniformData(r.frameCmd, 0, unsafe.Pointer(&b.mvp[0]), uint32(unsafe.Sizeof(b.mvp)))
			}

			if b.pipe == pipeWater {
				sdl.PushGPUFragmentUniformData(r.frameCmd, 0, unsafe.Pointer(&b.params[0]), 4*4)
			}

			tsb[0].Texture = tex
			tsb[0].Sampler = r.samplerForPrefs(prefs)
			numTex := uint32(1)
			if b.pipe == pipeWorld || b.pipe == pipeWorldAlphaTest ||
				b.pipe == pipeSky || b.pipe == pipeAliasFullbright {
				if b.tex2 != nil {
					tsb[1].Texture = b.tex2
				} else {
					tsb[1].Texture = tex
				}
				tsb[1].Sampler = r.linearSampler
				numTex = 2
			}
			sdl.BindGPUFragmentSamplers(pass, 0, &tsb[0], numTex)

			sdl.DrawGPUIndexedPrimitives(pass, b.numIndices, 1, b.firstIndex, 0, 0)
		}

		if r.hasViewport != 0 {
			vp := sdl.GPUViewport{X: 0.0, Y: 0.0, W: float32(r.sceneWidth), H: float32(r.sceneHeight), MinDepth: 0.0, MaxDepth: 1.0}
			sdl.SetGPUViewport(pass, &vp)
		}
	}

	if numBatches != 0 {
		vb := sdl.GPUBufferBinding{Buffer: r.uiVertexBuffer}
		sdl.BindGPUVertexBuffers(pass, 0, &vb, 1)

		for i := range numBatches {
			b := &batches[i]
			var tsb sdl.GPUTextureSamplerBinding
			var ortho [16]float32
			prefs := 0

			tex := r.lookupTexture(b.texNum, &prefs)
			if tex == nil {
				continue
			}

			if b.alphaTest != 0 {
				sdl.BindGPUGraphicsPipeline(pass, r.uiAlphaTestPipe)
			} else {
				sdl.BindGPUGraphicsPipeline(pass, r.uiPipe)
			}

			ortho[0] = 2.0 / b.orthoW
			ortho[5] = -2.0 / b.orthoH
			ortho[10] = 1.0
			ortho[12] = -1.0
			ortho[13] = 1.0
			ortho[15] = 1.0
			sdl.PushGPUVertexUniformData(r.frameCmd, 0, unsafe.Pointer(&ortho[0]), uint32(unsafe.Sizeof(ortho)))

			tsb.Texture = tex
			tsb.Sampler = r.samplerForPrefs(prefs)
			sdl.BindGPUFragmentSamplers(pass, 0, &tsb, 1)

			sdl.DrawGPUPrimitives(pass, b.numVerts, 1, b.firstVert, 0)
		}
	}

	sdl.EndGPURenderPass(pass)
}

func (r *Renderer) recordPostPass(swapTex *sdl.GPUTexture, swapW, swapH uint32, src *sdl.GPUTexture) {
	var ct sdl.GPUColorTargetInfo
	var tsb sdl.GPUTextureSamplerBinding
	var ubo struct {
		blend    [4]float32
		gamma    float32
		contrast float32
		pad      [2]float32
	}

	ct.Texture = swapTex
	ct.LoadOp = sdl.GPU_LOADOP_DONT_CARE
	ct.StoreOp = sdl.GPU_STOREOP_STORE

	pass := sdl.BeginGPURenderPass(r.frameCmd, &ct, 1, nil)
	if pass == nil {
		return
	}

	sdl.BindGPUGraphicsPipeline(pass, r.postPipe)

	ubo.blend = r.postBlend
	ubo.gamma = r.postGamma * r.crtGamma
	ubo.contrast = r.postContrast
	sdl.PushGPUFragmentUniformData(r.frameCmd, 0, unsafe.Pointer(&ubo), uint32(unsafe.Sizeof(ubo)))

	tsb.Texture = src
	tsb.Sampler = r.nearestClampSampler
	sdl.BindGPUFragmentSamplers(pass, 0, &tsb, 1)

	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)

	sdl.EndGPURenderPass(pass)
}

func (r *Renderer) ensureCRTTargets() int {
	if r.crtTex[0] != nil && r.crtTex[1] != nil {
		return 1
	}

	// &info goes to SDL, so it lives on the heap: not before the early return
	var info sdl.GPUTextureCreateInfo
	info.Type = sdl.GPU_TEXTURETYPE_2D
	info.Format = sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM
	info.Usage = sdl.GPU_TEXTUREUSAGE_COLOR_TARGET | sdl.GPU_TEXTUREUSAGE_SAMPLER
	info.Width = r.sceneWidth
	info.Height = r.sceneHeight
	info.LayerCountOrDepth = 1
	info.NumLevels = 1
	info.SampleCount = sdl.GPU_SAMPLECOUNT_1

	for i := range 2 {
		if r.crtTex[i] == nil {
			r.crtTex[i] = sdl.CreateGPUTexture(r.device, &info)
		}
		if r.crtTex[i] == nil {
			return 0
		}
	}

	return 1
}

func (r *Renderer) recordCRTPass(cb *sdl.GPUCommandBuffer, pipe *sdl.GPUGraphicsPipeline, src, dst *sdl.GPUTexture) {
	var ct sdl.GPUColorTargetInfo
	var tsb sdl.GPUTextureSamplerBinding
	var ubo struct {
		res [2]float32
		pad [2]float32
	}

	ct.Texture = dst
	ct.LoadOp = sdl.GPU_LOADOP_DONT_CARE
	ct.StoreOp = sdl.GPU_STOREOP_STORE
	ct.Cycle = true

	pass := sdl.BeginGPURenderPass(cb, &ct, 1, nil)
	if pass == nil {
		return
	}

	// mask density tracks ~480 logical pixels across, not the physical resolution;
	// scale 1 would alias the mask away, so small windows get a coarser grid instead
	scale := max(int(float32(r.sceneWidth)/480.0+0.5), 2)
	ubo.res[0] = float32(r.sceneWidth) / float32(scale)
	ubo.res[1] = float32(r.sceneHeight) / float32(scale)

	sdl.BindGPUGraphicsPipeline(pass, pipe)
	sdl.PushGPUFragmentUniformData(cb, 0, unsafe.Pointer(&ubo), uint32(unsafe.Sizeof(ubo)))

	tsb.Texture = src
	tsb.Sampler = r.linearClampSampler
	sdl.BindGPUFragmentSamplers(pass, 0, &tsb, 1)

	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)

	sdl.EndGPURenderPass(pass)
}

func (r *Renderer) recordCRTChain(cb *sdl.GPUCommandBuffer) *sdl.GPUTexture {
	src := r.sceneColor

	r.crtGamma = 1.0
	if (CRTDotBloom.Float() == 0 && CRTPhosphor.Float() == 0) || r.ensureCRTTargets() == 0 {
		return src
	}

	if CRTDotBloom.Float() != 0 {
		r.recordCRTPass(cb, r.crtBloomPipe, src, r.crtTex[0])
		src = r.crtTex[0]
	}
	if CRTPhosphor.Float() != 0 {
		dst := r.crtTex[0]
		if src == r.crtTex[0] {
			dst = r.crtTex[1]
		}
		r.recordCRTPass(cb, r.crtPhosphorPipe, src, dst)
		src = dst
	}

	// gamma lift compensating perceived brightness lost to the masks
	if CRTDotBloom.Float() != 0 && CRTPhosphor.Float() != 0 {
		r.crtGamma = 0.82
	} else {
		r.crtGamma = 0.94
	}
	return src
}

// CRTGamma is the gamma the CRT passes add to the picture, 1 when they are
// off.
func (r *Renderer) CRTGamma() float32 {
	return r.crtGamma
}

// endDeviceFrame reports whether a frame went to the device.
func (r *Renderer) endDeviceFrame() bool {
	var swapTex *sdl.GPUTexture
	var swapW, swapH uint32

	if r.device == nil || r.frameCmd == nil {
		return false
	}

	r.recordScenePass()

	postSrc := r.recordCRTChain(r.frameCmd)

	if !sdl.WaitAndAcquireGPUSwapchainTexture(r.frameCmd, r.deviceWindow, &swapTex, &swapW, &swapH) {
		swapTex = nil
	}

	if swapTex != nil {
		r.recordPostPass(swapTex, swapW, swapH, postSrc)
	}

	sdl.SubmitGPUCommandBuffer(r.frameCmd)
	r.frameCmd = nil

	// presenting submit triggers SDL's own deferred cleanup
	if swapTex != nil {
		r.uploadInFlight = 0
	}

	return true
}

// SceneMatrices copies out the matrices and the viewport of the 3D view drawn
// last and reports whether there was one.
func (r *Renderer) SceneMatrices(modelView, projection []float32, viewport []int) bool {
	if r.autoidValid == 0 {
		return false
	}
	copy(modelView, r.autoidModelView[:])
	copy(projection, r.autoidProjection[:])
	copy(viewport, r.autoidViewport[:])
	return true
}

// ReadPixels reads the scene of the frame into rgb: 3 bytes a pixel, rows
// bottom-up, and reports whether it could.
func (r *Renderer) ReadPixels(rgb []byte, width, height uint32) bool {
	var cmdBuf *sdl.GPUCommandBuffer
	var region sdl.GPUTextureRegion
	var transfer sdl.GPUTextureTransferInfo

	if r.device == nil || r.sceneColor == nil || width != r.sceneWidth || height != r.sceneHeight {
		return false
	}

	needed := width * height * 4
	if r.readbackBuffer != nil && r.readbackSize < needed {
		sdl.ReleaseGPUTransferBuffer(r.device, r.readbackBuffer)
		r.readbackBuffer = nil
	}
	if r.readbackBuffer == nil {
		var info sdl.GPUTransferBufferCreateInfo
		info.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_DOWNLOAD
		info.Size = needed
		r.readbackBuffer = sdl.CreateGPUTransferBuffer(r.device, &info)
		if r.readbackBuffer == nil {
			return false
		}
		r.readbackSize = needed
	}

	// mid-frame: flush the open cmdbuf so the shot has this frame, skipping its presentation
	if r.frameCmd != nil {
		r.recordScenePass()
		cmdBuf = r.frameCmd
		r.frameCmd = nil
	} else {
		cmdBuf = sdl.AcquireGPUCommandBuffer(r.device)
		if cmdBuf == nil {
			return false
		}
	}

	readTex := r.recordCRTChain(cmdBuf)

	copyPass := sdl.BeginGPUCopyPass(cmdBuf)

	region.Texture = readTex
	region.W = width
	region.H = height
	region.D = 1

	transfer.TransferBuffer = r.readbackBuffer

	sdl.DownloadFromGPUTexture(copyPass, &region, &transfer)
	sdl.EndGPUCopyPass(copyPass)

	fence := sdl.SubmitGPUCommandBufferAndAcquireFence(cmdBuf)
	if fence == nil {
		return false
	}
	sdl.WaitForGPUFences(r.device, true, &fence, 1)
	sdl.ReleaseGPUFence(r.device, fence)

	mapped := sdl.MapGPUTransferBuffer(r.device, r.readbackBuffer, false)
	if mapped == nil {
		return false
	}
	pixels := unsafe.Slice((*byte)(mapped), needed)

	// flip to bottom-up and drop alpha, glReadPixels convention
	for y := range height {
		src := pixels[(height-1-y)*width*4:]
		dst := rgb[y*width*3:]
		for x := range width {
			dst[x*3+0] = src[x*4+0]
			dst[x*3+1] = src[x*4+1]
			dst[x*3+2] = src[x*4+2]
		}
	}

	sdl.UnmapGPUTransferBuffer(r.device, r.readbackBuffer)
	return true
}
