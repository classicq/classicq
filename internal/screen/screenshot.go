// Copyright (C) 1996-2003 Id Software, Inc., A Nourai
// Copyright (C) 2005-2007, 2009-2011 Mark Olsen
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

package screen

import (
	"fmt"
	"os"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const defaultScreenshotFormat = "png"

var screenshotFormat = cvar.Var{Name: "sshot_format", Default: defaultScreenshotFormat}
var screenshotDir = cvar.Var{Name: "sshot_dir", Default: ""}
var pngCompressionLevel = cvar.Var{Name: "image_png_compression_level", Default: "1"}

type imageFormat int

const (
	imagePCX imageFormat = iota
	imageTGA
	imageJPEG
	imagePNG
)

// RegisterImage registers the variables of the screenshots.
func RegisterImage() {
	cvar.SetGroup(cvar.GroupScreenshots)

	cvar.Register(&pngCompressionLevel)

	cvar.ResetGroup()
}

func screenshotExt(format imageFormat) string {
	switch format {
	case imagePCX:
		return ".pcx"
	case imageTGA:
		return ".tga"
	case imageJPEG:
		return ".jpg"
	case imagePNG:
		return ".png"
	}
	sys.Fatalf("SShot_ExtForFormat: unknown format")
	return "err"
}

// screenshotFormatForName picks the format by the extension of name. No
// screenshot is written as JPEG.
func screenshotFormatForName(name string) imageFormat {
	ext := qtext.Ext(name)

	if qtext.CompareFold(ext, "tga") == 0 {
		return imageTGA
	} else if qtext.CompareFold(ext, "png") == 0 {
		return imagePNG
	} else if qtext.CompareFold(screenshotFormat.String(), "tga") == 0 {
		return imageTGA
	} else if qtext.CompareFold(screenshotFormat.String(), "png") == 0 {
		return imagePNG
	}
	return imagePNG
}

// Screenshot writes the frame on the screen to the file name, in the format
// of its extension, and returns client.ShotSuccess or client.ShotFailed.
func (s *Screen) Screenshot(name string) int {
	success := client.ShotFailed

	if qtext.At(name, 0) == '/' {
		name = name[1:]
	}
	format := screenshotFormatForName(name)
	name = qtext.ForceExt(name, screenshotExt(format))
	bufferSize := s.renderer.FrameWidth * s.renderer.FrameHeight * 3

	buffer := make([]byte, bufferSize)

	s.renderer.ReadPixels(buffer, uint32(s.renderer.FrameWidth), uint32(s.renderer.FrameHeight))

	if format == imagePNG {
		s.client.ApplyPost(buffer)
		if err := image.WritePNG(name, int(pngCompressionLevel.Float()), buffer, s.renderer.FrameWidth, s.renderer.FrameHeight); err == nil {
			success = client.ShotSuccess
		} else {
			success = client.ShotFailed
		}
	}

	if format == imageTGA {
		// swap rgb to bgr
		for i := 0; i < bufferSize; i += 3 {
			buffer[i], buffer[i+2] = buffer[i+2], buffer[i]
		}
		s.client.ApplyPost(buffer)
		if err := image.WriteTGA(name, buffer, s.renderer.FrameWidth, s.renderer.FrameHeight); err == nil {
			success = client.ShotSuccess
		} else {
			success = client.ShotFailed
		}
	}

	return success
}

func (s *Screen) screenshotCommand() {
	var name, ext string

	shotDir := screenshotDir.String()
	if shotDir == "" {
		shotDir = s.client.Session.GameDirFile
	}

	if qtext.Argc() == 2 {
		name = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	} else if qtext.Argc() == 1 {
		// find a file name to save it to

		if qtext.CompareFold(screenshotFormat.String(), "tga") == 0 {
			ext = "tga"
		}

		if qtext.CompareFold(screenshotFormat.String(), "png") == 0 {
			ext = "png"
		}
		if ext == "" {
			ext = defaultScreenshotFormat
		}

		i := 0
		for i = 0; i < 999; i++ {
			name = fmt.Sprintf("classicq%03d.%s", i, ext)
			f, err := os.Open(fmt.Sprintf("%s/%s/%s", fs.BaseDir, shotDir, name))
			if err != nil {
				break // file doesn't exist
			}
			f.Close()
		}
		if i == 1000 {
			console.Printf("Error: Cannot create more than 1000 screenshots\n")
			return
		}
	} else {
		console.Printf("Usage: %s [filename]\n", qtext.Argv(0))
		return
	}

	filename := name
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	success := s.Screenshot(fmt.Sprintf("%s/%s", shotDir, filename))
	if success != client.ShotFailedQuiet {
		verb := "Couldn't write"
		if success == client.ShotSuccess {
			verb = "Wrote"
		}
		console.Printf("%s %s\n", verb, name)
	}
}

func (s *Screen) checkAutoScreenshot() {
	exts := []string{"pcx", "tga", "png", "jpg"}

	if s.client.AutoShotCountdown == 0 {
		return
	}
	s.client.AutoShotCountdown--
	if s.client.AutoShotCountdown != 0 {
		return
	}

	if s.client.Game.Intermission == 0 {
		return
	}

	filename := s.client.AutoMatchName
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	shotDir := screenshotDir.String()
	if shotDir == "" {
		shotDir = s.client.Session.GameDirFile
	}
	ext := screenshotExt(screenshotFormatForName(filename))

	fullSavedName := fmt.Sprintf("%s/%s", shotDir, s.client.AutoMatchName)
	num, ok := fs.NextFreeSuffix(fullSavedName, exts)
	if !ok {
		console.Printf("Error: no available filenames\n")
		return
	}

	savedName := qtext.Truncate(fmt.Sprintf("%s_%03d%s", s.client.AutoMatchName, num, ext), 2*qtext.MaxOSPath)
	fullSavedName = fmt.Sprintf("%s/%s", shotDir, savedName)

	if s.Screenshot(fullSavedName) == client.ShotSuccess {
		console.Printf("Match scoreboard saved to %s\n", savedName)
	}
}
