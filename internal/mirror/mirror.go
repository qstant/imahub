// Package mirror 把项目源码目录转换成 .md 镜像文档，目录层级与源码对齐。
package mirror

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// Options 源码镜像选项。
type Options struct {
	SrcDir       string
	OutDir       string
	ExcludeDirs  []string
	ExcludeExts  []string
	Force        bool
}

// Result 统计。
type Result struct {
	Files   int
	Skipped int
	Dirs    int
}

// textExts 是会被转为 MD 的源码/文本格式（二进制跳过）。
var textExts = map[string]bool{
	"go": true, "py": true, "js": true, "ts": true, "jsx": true, "tsx": true,
	"java": true, "c": true, "cpp": true, "h": true, "hpp": true, "rs": true,
	"rb": true, "php": true, "sh": true, "bash": true, "zsh": true, "sql": true,
	"html": true, "htm": true, "css": true, "scss": true, "less": true,
	"json": true, "yaml": true, "yml": true, "toml": true, "ini": true, "conf": true,
	"md": true, "markdown": true, "txt": true, "csv": true, "xml": true,
	"proto": true, "gradle": true, "make": true, "dockerfile": true,
}

func inList(s string, list []string) bool {
	for _, x := range list {
		if strings.EqualFold(s, x) {
			return true
		}
	}
	return false
}

// isTextFile 读取前 8KB 判断是否为文本（UTF-8 且无 NUL）。
func isTextFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	buf = buf[:n]
	for _, b := range buf {
		if b == 0 {
			return false
		}
	}
	return utf8.Valid(buf)
}

// langOf 返回 markdown 代码块语言标记。
func langOf(ext string) string {
	switch ext {
	case "md", "markdown":
		return "markdown"
	case "json":
		return "json"
	case "yaml", "yml":
		return "yaml"
	case "sh", "bash", "zsh":
		return "bash"
	case "py":
		return "python"
	case "go":
		return "go"
	case "js":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	case "html", "htm":
		return "html"
	case "css":
		return "css"
	case "sql":
		return "sql"
	default:
		return ext
	}
}

// Run 执行源码→MD 镜像转换。
func Run(opt Options) (Result, error) {
	res := Result{}
	srcAbs, err := filepath.Abs(opt.SrcDir)
	if err != nil {
		return res, err
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return res, err
	}
	if !info.IsDir() {
		return res, fmt.Errorf("源路径不是目录: %s", opt.SrcDir)
	}
	outAbs, err := filepath.Abs(opt.OutDir)
	if err != nil {
		return res, err
	}
	// 不允许输出到源目录内部（避免递归）
	if strings.HasPrefix(outAbs, srcAbs+string(os.PathSeparator)) {
		return res, fmt.Errorf("输出目录不能在源目录内部")
	}
	if err := os.MkdirAll(outAbs, 0755); err != nil {
		return res, err
	}

	// 先建目录镜像（含空目录）
	filepath.WalkDir(srcAbs, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(srcAbs, path)
		name := d.Name()
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(name, ".") || inList(name, opt.ExcludeDirs) {
			return filepath.SkipDir
		}
		mirrorDir := filepath.Join(outAbs, rel)
		os.MkdirAll(mirrorDir, 0755)
		res.Dirs++
		return nil
	})

	// 再转文件
	var files []string
	filepath.WalkDir(srcAbs, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			rel, _ := filepath.Rel(srcAbs, path)
			if rel != "." && (strings.HasPrefix(name, ".") || inList(name, opt.ExcludeDirs)) {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, path)
		return nil
	})
	sort.Strings(files)

	// 生成每个目录的 INDEX.md（目录索引）
	dirFiles := map[string][]string{}
	for _, f := range files {
		dirFiles[filepath.Dir(f)] = append(dirFiles[filepath.Dir(f)], f)
	}

	for _, srcFile := range files {
		rel, _ := filepath.Rel(srcAbs, srcFile)
		relSlash := filepath.ToSlash(rel)
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(srcFile), "."))
		if inList(ext, opt.ExcludeExts) {
			res.Skipped++
			continue
		}
		data, err := os.ReadFile(srcFile)
		if err != nil || len(data) > 20<<20 { // 单文件 >20MB 跳过
			res.Skipped++
			continue
		}
		isText := textExts[ext] || ext == "" || isTextFile(srcFile)
		if !isText {
			res.Skipped++
			continue
		}
		content := string(data)
		if !utf8.ValidString(content) {
			res.Skipped++
			continue
		}
		// 输出：目录层级/文件名.md
		outPath := filepath.Join(outAbs, filepath.Dir(rel), strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))+".md")
		// 若原名已是 .md，避免重复
		if ext == "md" || ext == "markdown" {
			outPath = filepath.Join(outAbs, rel)
		}
		var b strings.Builder
		b.WriteString("# 源码镜像: " + relSlash + "\n\n")
		b.WriteString("> 本文件由 imahub convert 自动生成，内容与原文件逐字一致，仅用于知识库检索。\n\n")
		b.WriteString("```" + langOf(ext) + "\n")
		b.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("```\n")
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			continue
		}
		if err := os.WriteFile(outPath, []byte(b.String()), 0644); err != nil {
			continue
		}
		res.Files++
	}

	// 生成各目录索引 INDEX.md，方便导航
	for dir, fs := range dirFiles {
		relDir, _ := filepath.Rel(srcAbs, dir)
		idxPath := filepath.Join(outAbs, relDir, "INDEX.md")
		var b strings.Builder
		b.WriteString("# 目录索引: " + filepath.ToSlash(relDir) + "\n\n")
		sort.Strings(fs)
		for _, f := range fs {
			frel, _ := filepath.Rel(srcAbs, f)
			fext := strings.ToLower(strings.TrimPrefix(filepath.Ext(f), "."))
			if inList(fext, opt.ExcludeExts) {
				continue
			}
			mdName := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)) + ".md"
			b.WriteString("- [" + filepath.ToSlash(frel) + "](" + mdName + ")\n")
		}
		os.WriteFile(idxPath, []byte(b.String()), 0644)
	}
	return res, nil
}
