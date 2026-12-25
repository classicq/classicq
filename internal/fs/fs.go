// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2007 Mark Olsen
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

package fs

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

/*
All of Quake's data access is through a hierarchic file system, but the
contents of the file system can be transparently merged from several sources.

The "base directory" is the path to the directory holding the quake.exe and
all game directories. The "game directory" is the first tree on the search
path and directory that all generated files (savegames, screenshots, demos,
config files) will be saved to.
*/

// GameDirName is the name of the game directory, without its path.
var GameDirName string

// Left behind by the last Open: the size of the file and where it was
// found.
var (
	FileSize int
	NetPath  string
)

// The directories of the running game.
var (
	GameDir string // the game directory, with its path
	BaseDir string // the base directory generated files are written under
)

// in memory
type packfile struct {
	name             string
	filepos, filelen int32
}

type pack struct {
	filename string
	handle   *os.File
	numfiles int
	files    []packfile
}

// on disk: "PACK", dirofs, dirlen; then 64 byte entries of name[56], filepos, filelen
const (
	dpackheaderSize = 12
	dpackfileSize   = 64
	dpackfileName   = 56
)

type searchpath struct {
	filename string
	pack     *pack // only one of filename / pack will be used
	next     *searchpath
}

// SearchPaths is the head of the search path, the place looked in first.
var SearchPaths *searchpath

// BaseSearchPaths is the part of the search path that stays when the game
// directory changes.
var BaseSearchPaths *searchpath

func fileLength(f *os.File) int {
	pos, _ := f.Seek(0, io.SeekCurrent)
	end, _ := f.Seek(0, io.SeekEnd)
	f.Seek(pos, io.SeekStart)
	return int(end)
}

// OpenRead opens a file by its real path, outside the search path. It
// returns the file and its length, or nil and -1.
func OpenRead(path string) (*os.File, int) {
	f, err := os.Open(path)
	if err != nil {
		return nil, -1
	}
	return f, fileLength(f)
}

// WriteFile writes data to a file under the base directory, creating the
// directories on the way.
func WriteFile(filename string, data []byte) bool {
	name := qtext.Truncate(BaseDir+"/"+filename, qtext.MaxOSPath)

	f, err := os.Create(name)
	if err != nil {
		CreatePath(name)
		if f, err = os.Create(name); err != nil {
			return false
		}
	}

	sys.Printf("FS_WriteFile: %s\n", name)
	f.Write(data)
	f.Close()
	return true
}

// CreatePath creates the directories leading to path, not path itself.
func CreatePath(path string) {
	if path == "" {
		return
	}
	for i := 1; i < len(path); i++ {
		if path[i] == '/' || (runtime.GOOS == "windows" && path[i] == '\\') {
			sys.Mkdir(path[:i])
		}
	}
}

func compareName(p packfile, name string) int {
	return strings.Compare(p.name, name)
}

// Open finds the file in the search path and returns it positioned at the
// data, with the length, or nil and -1. It sets FileSize and NetPath.
func Open(filename string) (*os.File, int) {
	FileSize = -1
	NetPath = ""

	// search through the path, one element at a time
	for search := SearchPaths; search != nil; search = search.next {

		// is the element a pak file?
		if search.pack != nil {
			// look through all the pak file elements
			pak := search.pack
			if i, found := slices.BinarySearchFunc(pak.files, filename, compareName); found {
				pakfile := &pak.files[i]
				if cvar.Developer.Float() != 0 {
					sys.Printf("PackFile: %s : %s\n", pak.filename, filename)
				}
				// open a new file on the pakfile
				f, err := os.Open(pak.filename)
				if err != nil {
					sys.Fatalf("Couldn't reopen %s", pak.filename)
				}
				f.Seek(int64(pakfile.filepos), io.SeekStart)
				FileSize = int(pakfile.filelen)
				NetPath = qtext.Truncate(fmt.Sprintf("%s#%d", pak.filename, i), qtext.MaxOSPath)
				return f, FileSize
			}
		} else {
			NetPath = qtext.Truncate(search.filename+"/"+filename, qtext.MaxOSPath)
			f, err := os.Open(NetPath)
			if err != nil {
				continue
			}
			if cvar.Developer.Float() != 0 {
				sys.Printf("FindFile: %s\n", NetPath)
			}
			FileSize = fileLength(f)
			return f, FileSize
		}
	}

	if cvar.Developer.Float() != 0 {
		sys.Printf("FindFile: can't find %s\n", filename)
	}
	return nil, -1
}

// Exists reports whether the search path has the file.
func Exists(filename string) bool {
	// search through the path, one element at a time
	for search := SearchPaths; search != nil; search = search.next {
		// is the element a pak file?
		if search.pack != nil {
			// look through all the pak file elements
			pak := search.pack
			if _, found := slices.BinarySearchFunc(pak.files, filename, compareName); found {
				return true
			}
		} else {
			NetPath = qtext.Truncate(search.filename+"/"+filename, qtext.MaxOSPath)
			f, err := os.Open(NetPath)
			if err != nil {
				continue
			}
			f.Close()
			return true
		}
	}
	return false
}

// Load reads a whole file from the search path, nil when it is not found.
func Load(path string) []byte {
	// look for it in the filesystem or pack files
	h, length := Open(path)
	FileSize = length
	if h == nil {
		return nil
	}

	buf := make([]byte, length)
	r, _ := io.ReadFull(h, buf)
	h.Close()
	if r != length {
		sys.Fatalf("FS_LoadFile: Error while reading file %s", path)
	}

	return buf
}

// Takes an explicit (not game tree related) path to a pak file.
// Loads the header and directory, adding the files at the beginning
// of the list so they override previous pack files.
func loadPack(packname string) *pack {
	packhandle, filelen := OpenRead(packname)
	if filelen == -1 {
		return nil
	}

	var header [dpackheaderSize]byte
	io.ReadFull(packhandle, header[:])
	if filelen < dpackheaderSize || header[0] != 'P' || header[1] != 'A' || header[2] != 'C' || header[3] != 'K' {
		sys.Fatalf("%s is not a packfile", packname)
	}
	dirofs := int32(binary.LittleEndian.Uint32(header[4:]))
	dirlen := int32(binary.LittleEndian.Uint32(header[8:]))

	if dirofs < 0 || dirlen < 0 || int(dirofs) > filelen || int(dirofs)+int(dirlen) > filelen || dirofs+dirlen < dirofs {
		sys.Fatalf("%s is a malformed packfile", packname)
	}

	p := &pack{filename: packname, handle: packhandle}
	p.numfiles = int(dirlen) / dpackfileSize
	p.files = make([]packfile, p.numfiles)

	info := make([]byte, dirlen)
	packhandle.Seek(int64(dirofs), io.SeekStart)
	io.ReadFull(packhandle, info)

	// parse the directory
	for i := 0; i < p.numfiles; i++ {
		e := info[i*dpackfileSize : (i+1)*dpackfileSize]
		j := 0
		for j < dpackfileName && e[j] != 0 {
			j++
		}
		if j == dpackfileName {
			sys.Fatalf("%s is a malformed packfile", packname)
		}
		f := &p.files[i]
		f.name = string(e[:j])
		f.filepos = int32(binary.LittleEndian.Uint32(e[dpackfileName:]))
		f.filelen = int32(binary.LittleEndian.Uint32(e[dpackfileName+4:]))
		if f.filepos < 0 || f.filelen < 0 || int(f.filepos) > filelen || int(f.filepos)+int(f.filelen) > filelen || f.filepos+f.filelen < f.filepos {
			sys.Fatalf("%s is a malformed packfile", packname)
		}
	}

	// Sort the entries by name to make it easier to search
	slices.SortFunc(p.files, func(a, b packfile) int { return strings.Compare(a.name, b.name) })

	return p
}

func closePack(p *pack) {
	p.handle.Close()
}

func freeSearchPaths(searchpaths *searchpath) {
	for t := searchpaths; t != nil; t = t.next {
		if t.pack != nil {
			closePack(t.pack)
		}
	}
}

// BaseDirs lists the directories that may hold game directories: next to
// the executable, the working directory and the user's. The last one is
// where files are written.
var BaseDirs []string

// Makes dir the game directory and puts it at the head of the search path,
// with its pak files in front of it.
func addDir(dir string) {
	if len(dir)+1 >= qtext.MaxOSPath {
		sys.Fatalf("Game directory path too long\n")
		return
	}

	p := strings.LastIndexByte(dir, '/')
	if p < 0 {
		return
	}

	if len(dir)-p+1 >= qtext.MaxQPath {
		sys.Fatalf("Game directory path too long\n")
		return
	}

	GameDirName = dir[p+1:]
	GameDir = dir

	for search := SearchPaths; search != nil; search = search.next {
		// Path already exists
		if search.filename == dir {
			return
		}
	}

	// add the directory to the search path
	firstsearch := &searchpath{filename: dir, next: SearchPaths}

	// add any pak files in the format pak0.pak pak1.pak, ...
	for i := 0; ; i++ {
		pakfile := qtext.Truncate(fmt.Sprintf("%s/pak%d.pak", dir, i), qtext.MaxOSPath)
		pak := loadPack(pakfile)
		if pak == nil {
			break
		}
		firstsearch = &searchpath{filename: pakfile, pack: pak, next: firstsearch}
	}

	// classicq.pak (engine bundle)
	pakfile := qtext.Truncate(dir+"/classicq.pak", qtext.MaxOSPath)
	if pak := loadPack(pakfile); pak != nil {
		firstsearch = &searchpath{filename: pakfile, pack: pak, next: firstsearch}
	}

	SearchPaths = firstsearch
}

// AddGameDir adds the game directory of that name under every base
// directory to the search path.
func AddGameDir(dir string) {
	for _, base := range BaseDirs {
		addDir(fmt.Sprintf("%s/%s", base, dir))
	}
}

// SetGameDir switches to another game directory: the search path drops
// the old one and gets the new one.
func SetGameDir(dir string) {
	if strings.Contains(dir, "..") || strings.Contains(dir, "/") || strings.Contains(dir, "\\") || strings.Contains(dir, ":") {
		console.Printf("Gamedir should be a single filename, not a path\n")
		return
	}

	if GameDirName == dir {
		return // still the same
	}

	// free up any current game dir info
	if SearchPaths != BaseSearchPaths {
		search := SearchPaths
		for search.next != BaseSearchPaths {
			search = search.next
		}
		search.next = nil
		freeSearchPaths(SearchPaths)
		SearchPaths = BaseSearchPaths
	}

	AddGameDir(dir)
}

// ReadOnlyDir is the directory of the executable, with the shipped data.
var ReadOnlyDir string

var (
	userDir   string
	legacyDir string
)

func hasSubdir(path, subpath string) bool {
	return sys.Exists(path + "/" + subpath)
}

// Init works out the base directories, picks the one to write to and
// builds the search path.
func Init() {
	ReadOnlyDir = sys.ExeDir()
	userDir = sys.UserDir()
	legacyDir = sys.LegacyDir()

	preferlegacy := false
	legacywritable := false

	if legacyDir != "" {
		if sys.Exists(legacyDir) && (hasSubdir(legacyDir, "id1") || hasSubdir(legacyDir, "classicq") || hasSubdir(legacyDir, "qw")) {
			legacywritable = sys.Writable(legacyDir)
			if legacywritable {
				preferlegacy = hasSubdir(legacyDir, "classicq/temp") // created by the match tools
			}
		} else {
			legacyDir = ""
		}
	}

	userwritable := false

	if userDir != "" {
		sys.Mkdir(userDir)

		if sys.Exists(userDir) {
			userwritable = sys.Writable(userDir)
		} else {
			userDir = ""
		}
	}

	if !legacywritable && !userwritable {
		orNone := func(s string) string {
			if s == "" {
				return "<none>"
			}
			return s
		}
		sys.Fatalf("Nowhere to write data. Check that either \"%s\" or \"%s\" is writable.\n", orNone(legacyDir), orNone(userDir))
	}

	BaseDirs = nil

	if ReadOnlyDir != "" {
		BaseDirs = append(BaseDirs, ReadOnlyDir)
	}

	if userDir != "" && preferlegacy {
		BaseDirs = append(BaseDirs, userDir)
	}

	if legacyDir != "" {
		BaseDirs = append(BaseDirs, legacyDir)
	}

	if userDir != "" && !preferlegacy {
		BaseDirs = append(BaseDirs, userDir)
	}

	// -basedir has been a no-op for a long time; C adds the user path again.
	if i := sys.Param("-basedir"); i != 0 && i < len(sys.Args())-1 && userDir != "" {
		BaseDir = strings.ReplaceAll(BaseDir, "\\", "/")
		BaseDirs = append(BaseDirs, userDir)
	}

	BaseDir = qtext.Truncate(BaseDirs[len(BaseDirs)-1], qtext.MaxOSPath)

	AddGameDir("id1")
	AddGameDir("classicq")
	AddGameDir("qw")

	if n := len(BaseDir); n > 0 && BaseDir[n-1] == '/' {
		BaseDir = BaseDir[:n-1]
	}

	// any set gamedirs will be freed up to here
	BaseSearchPaths = SearchPaths

	// the user might want to override default game directory
	i := sys.Param("-game")
	if i == 0 {
		i = sys.Param("+gamedir")
	}
	if i != 0 && i < len(sys.Args())-1 {
		SetGameDir(sys.Args()[i+1])
	}
}

// Shutdown closes the pak files.
func Shutdown() {
	freeSearchPaths(SearchPaths)
	SearchPaths = nil
}

// PathCommand is the path command: it prints the search path.
func PathCommand() {
	console.Printf("Current search path:\n")
	for s := SearchPaths; s != nil; s = s.next {
		if s == BaseSearchPaths {
			console.Printf("----------\n")
		}
		if s.pack != nil {
			console.Printf("%s (%d files)\n", s.pack.filename, s.pack.numfiles)
		} else {
			console.Printf("%s\n", s.filename)
		}
	}
}
