// Package pack turns a folder into the gzip tar `dcloud deploy` uploads for a service deployed from a dcloud.yaml file.
//
// What goes in: every file under the folder except what its .gitignore files (at any level) and a .dcloudignore at the root exclude, and never
// .git or .dcloud. The archive is reproducible: entries in name order, no times, owners or user names, modes 0644 or 0755, so the same files give
// the same sha256 (and the same upload).
package pack

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// MaxBytes is the largest archive the API accepts.
const MaxBytes = 512 << 20

// Result says what was packed.
type Result struct {
	Files int
	Bytes int64 // the files' total size, before compression
}

// Pack writes dir as a gzip tar to w.
func Pack(dir string, w io.Writer) (Result, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return Result{}, fmt.Errorf("%s is not a folder", dir)
	}
	files, err := walk(root)
	if err != nil {
		return Result{}, err
	}
	gz, _ := gzip.NewWriterLevel(w, gzip.BestCompression)
	gz.ModTime = time.Time{}
	tw := tar.NewWriter(gz)
	var res Result
	for _, f := range files {
		full := filepath.Join(root, filepath.FromSlash(f.rel))
		h := &tar.Header{Name: f.rel, Format: tar.FormatPAX, ModTime: time.Unix(0, 0)}
		switch {
		case f.mode&fs.ModeSymlink != 0:
			dest, err := os.Readlink(full)
			if err != nil {
				return res, err
			}
			h.Typeflag, h.Linkname, h.Mode = tar.TypeSymlink, dest, 0o777
		default:
			h.Typeflag, h.Size, h.Mode = tar.TypeReg, f.size, 0o644
			if f.mode&0o100 != 0 {
				h.Mode = 0o755
			}
		}
		if err := tw.WriteHeader(h); err != nil {
			return res, err
		}
		if h.Typeflag == tar.TypeReg {
			r, err := os.Open(full)
			if err != nil {
				return res, err
			}
			n, err := io.Copy(tw, r)
			r.Close()
			if err != nil {
				return res, err
			}
			res.Bytes += n
		}
		res.Files++
	}
	if err := tw.Close(); err != nil {
		return res, err
	}
	return res, gz.Close()
}

type file struct {
	rel  string // slash-separated, relative to the root
	mode fs.FileMode
	size int64
}

// walk lists the files to pack, in name order, applying the ignore files as it descends.
func walk(root string) ([]file, error) {
	var out []file
	var visit func(dir string, rules []rule) error
	visit = func(rel string, rules []rule) error {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if r, err := readRules(filepath.Join(abs, ".gitignore"), rel); err == nil {
			rules = append(append([]rule(nil), rules...), r...)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		ents, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
		for _, e := range ents {
			name := e.Name()
			p := path.Join(rel, name)
			if rel == "" && (name == ".git" || name == ".dcloud") {
				continue
			}
			if name == ".git" {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			isDir := info.IsDir()
			if ignored(rules, p, isDir) {
				continue
			}
			switch {
			case isDir:
				if err := visit(p, rules); err != nil {
					return err
				}
			case info.Mode().IsRegular() || info.Mode()&fs.ModeSymlink != 0:
				out = append(out, file{rel: p, mode: info.Mode(), size: info.Size()})
			}
		}
		return nil
	}
	base, err := readRules(filepath.Join(root, ".dcloudignore"), "")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return out, visit("", base)
}

// rule is one ignore pattern, from the ignore file in dir.
type rule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

func readRules(file, dir string) ([]rule, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []rule
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := rule{}
		if strings.HasPrefix(line, "!") {
			r.negate, line = true, line[1:]
		}
		line = strings.TrimPrefix(line, `\`)
		if strings.HasSuffix(line, "/") {
			r.dirOnly, line = true, strings.TrimSuffix(line, "/")
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		pat := globRegexp(line)
		prefix := ""
		if dir != "" {
			prefix = regexp.QuoteMeta(dir) + "/"
		}
		if anchored {
			r.re = regexp.MustCompile("^" + prefix + pat + "(/.*)?$")
		} else {
			r.re = regexp.MustCompile("^" + prefix + "(.*/)?" + pat + "(/.*)?$")
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

// globRegexp turns a gitignore glob into a regexp: ** any path, * anything but /, ? one character but /, [..] a class.
func globRegexp(g string) string {
	var b strings.Builder
	for i := 0; i < len(g); i++ {
		c := g[i]
		switch {
		case c == '*' && i+1 < len(g) && g[i+1] == '*':
			b.WriteString(".*")
			i++
			if i+1 < len(g) && g[i+1] == '/' {
				i++
			}
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '[':
			j := strings.IndexByte(g[i:], ']')
			if j < 0 {
				b.WriteString(`\[`)
				continue
			}
			b.WriteString(g[i : i+j+1])
			i += j
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// ignored: the last matching rule decides (a negation brings a path back); a directory-only rule matches a directory and what is under it.
func ignored(rules []rule, p string, isDir bool) bool {
	out := false
	for _, r := range rules {
		if !r.re.MatchString(p) {
			continue
		}
		if r.dirOnly && !isDir { // a dir-only rule reaches a file only through its folder, which the walk never enters
			continue
		}
		out = !r.negate
	}
	return out
}
