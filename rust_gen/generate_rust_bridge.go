// Copyright (c) 2026 Nick Rowley
// All rights reserved.
// Use of this source code is governed by an MIT-style license that can be
// found in the LICENSE file.

package rust_gen

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"guify_my_script/internal_utils"
	"guify_my_script/logger"
)

// ArgMetaData tracks individual parameter identity alongside its parsed Rust type layout
type ArgMetaData struct {
	Name         string
	Type         string // "string", "*string", "bool", "int", "float", "*bool", "enum"
	RawType      string // original Rust type layout (e.g. "&str", "String", "i32", "u8")
	CastType     string
	EnumPath     string
	EnumVariants []string
}

// FuncMetaData tracks discovered Rust function metadata
type FuncMetaData struct {
	RustName       string
	GoName         string // PascalCase e.g. PrintGreeting
	BashName       string // snake_case e.g. print_greeting
	PackageName    string // crate name e.g. core_utils
	HasErrorReturn bool
	ReturnCount    int
	Args           []ArgMetaData
	CallPrefix     string // e.g. "core_utils::"
}

type RustEnumMeta struct {
	Path     string
	Variants []string
}

type rustEndpointScanStats struct {
	Found              int
	Exposed            int
	SkippedUnsupported int
}

// TemplateWrapper packages data for rendering the Rust bridge
type TemplateWrapper struct {
	CrateName    string
	Mods         []string // inline module declarations needed when sources are siblings (sameDir layout)
	Imports      []string
	NeedsStrconv bool
	Functions    []FuncMetaData
}

// Complete cross-boundary interop boilerplate definitions for Rust
const bridgeTemplate = `// Auto-generated and maintained by guify_my_script. DO NOT EDIT.
#![allow(dead_code)]
#![allow(unused_imports)]
#![allow(unused_variables)]

{{range .Mods}}mod {{.}};
{{end}}{{range .Imports}}use {{.}}::*;
{{end}}

// =====================================================================
// AUTOMATICALLY GENERATED C++ EXPORTS
// =====================================================================
{{range .Functions}}
#[no_mangle]
pub extern "C" fn Rust{{.GoName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{$arg.Name}}: {{if or (eq $arg.Type "string") (eq $arg.Type "*string") (eq $arg.Type "enum")}}*const std::os::raw::c_char{{else if eq $arg.Type "bool"}}std::os::raw::c_int{{else if eq $arg.Type "*bool"}}*const std::os::raw::c_int{{else}}{{$arg.RawType}}{{end}}{{end}}) -> std::os::raw::c_int {
{{range .Args}}{{$arg := .}}
{{if eq .Type "string"}}    let rust_{{.Name}} = if {{.Name}}.is_null() { "" } else { unsafe { std::ffi::CStr::from_ptr({{.Name}}) }.to_str().unwrap_or("") };
{{else if eq .Type "*string"}}    let rust_{{.Name}}: Option<String> = if {{.Name}}.is_null() { None } else {
        let value = unsafe { std::ffi::CStr::from_ptr({{.Name}}) }.to_string_lossy();
        if value.is_empty() { None } else { Some(value.into_owned()) }
    };
{{else if eq .Type "bool"}}    let rust_{{.Name}} = {{.Name}} != 0;
{{else if eq .Type "int"}}    let rust_{{.Name}} = {{.Name}};
{{else if eq .Type "float"}}    let rust_{{.Name}} = {{.Name}};
{{else if eq .Type "*bool"}}    let rust_{{.Name}} = if {{.Name}}.is_null() { None } else { Some(unsafe { *{{.Name}} } != 0) };
{{else if eq .Type "enum"}}    let enum_name_{{.Name}} = if {{.Name}}.is_null() { "" } else { unsafe { std::ffi::CStr::from_ptr({{.Name}}) }.to_str().unwrap_or("") };
    let rust_{{.Name}} = match enum_name_{{.Name}}.to_ascii_lowercase().as_str() {
{{range $variant := $arg.EnumVariants}}        "{{lower $variant}}" => {{$arg.EnumPath}}::{{$variant}},
{{end}}        _ => match enum_name_{{.Name}}.parse::<usize>() {
{{range $idx, $variant := $arg.EnumVariants}}            Ok({{$idx}}) => {{$arg.EnumPath}}::{{$variant}},
{{end}}            _ => { eprintln!("Invalid enum name or index for {{.Name}}: {}", enum_name_{{.Name}}); return 0; }
        }
    };
{{end}}{{end}}
{{if .HasErrorReturn}}
    let result = {{.CallPrefix}}{{.RustName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{if eq $arg.RawType "String"}}rust_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "&String"}}&rust_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "Option<&str>"}}rust_{{$arg.Name}}.as_deref(){{else if or (eq $arg.RawType "&Path") (eq $arg.RawType "&std::path::Path")}}std::path::Path::new(rust_{{$arg.Name}}){{else if or (eq $arg.RawType "PathBuf") (eq $arg.RawType "std::path::PathBuf")}}std::path::PathBuf::from(rust_{{$arg.Name}}){{else if or (eq $arg.RawType "&PathBuf") (eq $arg.RawType "&std::path::PathBuf")}}&std::path::PathBuf::from(rust_{{$arg.Name}}){{else}}rust_{{$arg.Name}}{{end}}{{end}});
    match result {
        Ok(_) => 1,
        Err(err) => {
            eprintln!("Pipeline Error in {{.RustName}}: {err}");
            0
        }
    }
{{else}}
    {{.CallPrefix}}{{.RustName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{if eq $arg.RawType "String"}}rust_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "&String"}}&rust_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "Option<&str>"}}rust_{{$arg.Name}}.as_deref(){{else if or (eq $arg.RawType "&Path") (eq $arg.RawType "&std::path::Path")}}std::path::Path::new(rust_{{$arg.Name}}){{else if or (eq $arg.RawType "PathBuf") (eq $arg.RawType "std::path::PathBuf")}}std::path::PathBuf::from(rust_{{$arg.Name}}){{else if or (eq $arg.RawType "&PathBuf") (eq $arg.RawType "&std::path::PathBuf")}}&std::path::PathBuf::from(rust_{{$arg.Name}}){{else}}rust_{{$arg.Name}}{{end}}{{end}});
    1
{{end}}
}

#[no_mangle]
pub extern "C" fn rust_{{.BashName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{$arg.Name}}: {{if or (eq $arg.Type "string") (eq $arg.Type "*string") (eq $arg.Type "enum")}}*const std::os::raw::c_char{{else if eq $arg.Type "bool"}}std::os::raw::c_int{{else if eq $arg.Type "*bool"}}*const std::os::raw::c_int{{else}}{{$arg.RawType}}{{end}}{{end}}) -> std::os::raw::c_int {
    Rust{{.GoName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{$arg.Name}}{{end}})
}
{{end}}

// =====================================================================
// AUTOMATICALLY GENERATED BASH CLI ROUTER
// =====================================================================
fn main() {
    let args: Vec<String> = std::env::args().collect();
    if args.len() < 2 {
        eprintln!("Error: Missing command function name");
        std::process::exit(1);
    }

    match args[1].as_str() {
{{range .Functions}}    "{{.BashName}}" => {
{{if .Args}}        if args.len() < {{add (len .Args) 2}} {
            eprintln!("Error: {{.BashName}} requires parameters");
            std::process::exit(1);
        }

        // Parse CLI parameters safely
{{range $idx, $arg := .Args}}
{{if eq $arg.Type "string"}}
        let cli_{{$arg.Name}} = &args[{{add $idx 2}}];
{{else if eq $arg.Type "*string"}}
        let raw_{{$arg.Name}} = &args[{{add $idx 2}}];
        let cli_{{$arg.Name}}: Option<String> = if raw_{{$arg.Name}}.is_empty() || raw_{{$arg.Name}} == "nil" || raw_{{$arg.Name}} == "null" || raw_{{$arg.Name}} == "none" {
            None
        } else {
            Some(raw_{{$arg.Name}}.to_string())
        };
{{else if eq $arg.Type "bool"}}
        let cli_{{$arg.Name}}: bool = match args[{{add $idx 2}}].to_lowercase().as_str() {
            "true" | "1" => true,
            "false" | "0" => false,
            _ => {
                eprintln!("Error: parameter '{{$arg.Name}}' must be a valid boolean evaluation");
                std::process::exit(1);
            }
        };
{{else if eq $arg.Type "*bool"}}
        let raw_{{$arg.Name}} = &args[{{add $idx 2}}];
        let cli_{{$arg.Name}}: Option<bool> = if raw_{{$arg.Name}}.is_empty() || raw_{{$arg.Name}} == "nil" || raw_{{$arg.Name}} == "null" || raw_{{$arg.Name}} == "none" {
            None
        } else {
            match raw_{{$arg.Name}}.to_lowercase().as_str() {
                "true" | "1" => Some(true),
                "false" | "0" => Some(false),
                _ => {
                    eprintln!("Error: parameter '{{$arg.Name}}' must be a valid boolean or nil");
                    std::process::exit(1);
                }
            }
        };
{{else if eq $arg.Type "int"}}
        let raw_{{$arg.Name}} = &args[{{add $idx 2}}];
        let cli_{{$arg.Name}}: {{$arg.RawType}} = match raw_{{$arg.Name}}.parse::<{{$arg.RawType}}>() {
            Ok(val) => val,
            Err(err) => {
                eprintln!("Error: parameter '{{$arg.Name}}' must be a valid integer ({{$arg.RawType}}): {err}");
                std::process::exit(1);
            }
        };
{{else if eq $arg.Type "float"}}
        let raw_{{$arg.Name}} = &args[{{add $idx 2}}];
        let cli_{{$arg.Name}}: {{$arg.RawType}} = match raw_{{$arg.Name}}.parse::<{{$arg.RawType}}>() {
            Ok(val) => val,
            Err(err) => {
                eprintln!("Error: parameter '{{$arg.Name}}' must be a valid float ({{$arg.RawType}}): {err}");
                std::process::exit(1);
            }
        };
{{else if eq $arg.Type "enum"}}
        let raw_{{$arg.Name}} = &args[{{add $idx 2}}];
        let cli_{{$arg.Name}} = match raw_{{$arg.Name}}.to_ascii_lowercase().as_str() {
{{range $variant := $arg.EnumVariants}}            "{{lower $variant}}" => {{$arg.EnumPath}}::{{$variant}},
{{end}}            _ => match raw_{{$arg.Name}}.parse::<usize>() {
{{range $idx, $variant := $arg.EnumVariants}}                Ok({{$idx}}) => {{$arg.EnumPath}}::{{$variant}},
{{end}}                _ => { eprintln!("Error: invalid enum name or index for '{{$arg.Name}}': {}", raw_{{$arg.Name}}); std::process::exit(1); }
            }
        };
{{end}}{{end}}
{{if .HasErrorReturn}}
        if let Err(err) = {{.CallPrefix}}{{.RustName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{if eq $arg.RawType "String"}}cli_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "&String"}}&cli_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "Option<&str>"}}cli_{{$arg.Name}}.as_deref(){{else if or (eq $arg.RawType "&Path") (eq $arg.RawType "&std::path::Path")}}std::path::Path::new(cli_{{$arg.Name}}){{else if or (eq $arg.RawType "PathBuf") (eq $arg.RawType "std::path::PathBuf")}}std::path::PathBuf::from(cli_{{$arg.Name}}){{else if or (eq $arg.RawType "&PathBuf") (eq $arg.RawType "&std::path::PathBuf")}}&std::path::PathBuf::from(cli_{{$arg.Name}}){{else}}cli_{{$arg.Name}}{{end}}{{end}}) {
            eprintln!("Execution Failure: {err}");
            std::process::exit(1);
        }
{{else}}
        {{.CallPrefix}}{{.RustName}}({{range $i, $arg := .Args}}{{if $i}}, {{end}}{{if eq $arg.RawType "String"}}cli_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "&String"}}&cli_{{$arg.Name}}.to_string(){{else if eq $arg.RawType "Option<&str>"}}cli_{{$arg.Name}}.as_deref(){{else if or (eq $arg.RawType "&Path") (eq $arg.RawType "&std::path::Path")}}std::path::Path::new(cli_{{$arg.Name}}){{else if or (eq $arg.RawType "PathBuf") (eq $arg.RawType "std::path::PathBuf")}}std::path::PathBuf::from(cli_{{$arg.Name}}){{else if or (eq $arg.RawType "&PathBuf") (eq $arg.RawType "&std::path::PathBuf")}}&std::path::PathBuf::from(cli_{{$arg.Name}}){{else}}cli_{{$arg.Name}}{{end}}{{end}});
{{end}}
{{else}}
{{if .HasErrorReturn}}
        if let Err(err) = {{.CallPrefix}}{{.RustName}}() {
            eprintln!("Execution Failure: {err}");
            std::process::exit(1);
        }
{{else}}
        {{.CallPrefix}}{{.RustName}}();
{{end}}
{{end}}
    }
{{end}}    unknown => {
        eprintln!("Error: Unknown function command '{unknown}'");
        std::process::exit(1);
    }
    }
}
`

// captureFileSnapshot captures the current state of all files under rootDir that match
// the auto-generated file patterns (Cargo.toml and src/lib.rs).
func captureFileSnapshot(rootDir string) map[string][]byte {
	snapshot := make(map[string][]byte)

	_ = filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		// Only capture files that discoverLibCrates might modify
		if info.IsDir() {
			return nil
		}

		relPath, _ := filepath.Rel(rootDir, path)
		fileName := filepath.Base(path)

		// Capture Cargo.toml files and src/lib.rs files
		if fileName == "Cargo.toml" || (filepath.Base(filepath.Dir(path)) == "src" && fileName == "lib.rs") {
			if content, readErr := os.ReadFile(path); readErr == nil {
				snapshot[relPath] = content
			}
		}

		return nil
	})

	return snapshot
}

// rollbackFileChanges restores files to their original state from the snapshot.
// It removes any files that were created and restores modified files.
func rollbackFileChanges(rootDir string, snapshot map[string][]byte) error {
	for relPath, originalContent := range snapshot {
		fullPath := filepath.Join(rootDir, relPath)

		// Check if file still exists
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			// File was deleted, but we only capture existing files, so this shouldn't happen
			// with our current snapshot logic. However, restore it anyway.
			if writeErr := os.WriteFile(fullPath, originalContent, 0644); writeErr != nil {
				return fmt.Errorf("failed to restore deleted file %s: %w", fullPath, writeErr)
			}
		} else {
			// Check if file was modified
			currentContent, readErr := os.ReadFile(fullPath)
			if readErr != nil {
				return fmt.Errorf("failed to read file %s for comparison: %w", fullPath, readErr)
			}

			if !bytes.Equal(currentContent, originalContent) {
				// File was modified, restore original
				if writeErr := os.WriteFile(fullPath, originalContent, 0644); writeErr != nil {
					return fmt.Errorf("failed to restore modified file %s: %w", fullPath, writeErr)
				}
			}
		}
	}

	// Now check for newly created files that weren't in the snapshot
	_ = filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}

		relPath, _ := filepath.Rel(rootDir, path)
		fileName := filepath.Base(path)

		// Only consider files that discoverLibCrates creates
		isAutoGenFile := fileName == "Cargo.toml" || (filepath.Base(filepath.Dir(path)) == "src" && fileName == "lib.rs")

		if isAutoGenFile {
			// Check if this file was in the original snapshot
			if _, exists := snapshot[relPath]; !exists {
				// This is a newly created file, remove it
				if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
					return fmt.Errorf("failed to remove newly created file %s: %w", path, removeErr)
				}
			}
		}

		return nil
	})

	return nil
}

// GetRustNonMainPackagesJSON scans the Rust project directory and returns a JSON array of discovered crates/modules.
func GetRustNonMainPackagesJSON(inputPath string, logLevel string, noUpdateMode bool) (string, error) {
	lvl := logger.ParseLogLevel(logLevel)

	if inputPath == "" {
		emptyJSON := "[]"
		logger.Info(lvl, "%s", emptyJSON)
		return emptyJSON, nil
	}

	absInput, err := filepath.Abs(inputPath)
	if err != nil {
		return "", fmt.Errorf("failed to canonicalize input path: %w", err)
	}

	targetDir, err := resolveRustProjectDir(absInput)
	if err != nil {
		return "", err
	}

	// If in no-update mode, capture file state before discoverLibCrates and rollback after
	var fileSnapshot map[string][]byte
	if noUpdateMode {
		fileSnapshot = captureFileSnapshot(targetDir)
	}

	var modules []string
	seenMods := make(map[string]bool)

	addMod := func(mod string) {
		if !seenMods[mod] && mod != "" {
			seenMods[mod] = true
			modules = append(modules, mod)
		}
	}

	// Discover lib crates under targetDir
	libCrateDirs := discoverLibCrates(targetDir, "", lvl)
	if len(libCrateDirs) == 0 {
		libCrateDirs = []string{targetDir}
	}

	for _, crateDir := range libCrateDirs {
		crateName := getCrateName(crateDir)
		if crateName == "" {
			crateName = filepath.Base(crateDir)
			crateName = strings.ReplaceAll(crateName, " ", "_")
			crateName = strings.ReplaceAll(crateName, "-", "_")
		}
		addMod(crateName)

		// Also find submodules in src/
		srcDir := filepath.Join(crateDir, "src")
		if entries, err := os.ReadDir(srcDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".rs") {
					base := strings.TrimSuffix(e.Name(), ".rs")
					if base != "lib" && base != "main" {
						addMod(fmt.Sprintf("%s::%s", crateName, rustModuleIdent(base)))
					}
				}
			}
		}
	}

	jsonData, err := json.Marshal(modules)
	if err != nil {
		return "", fmt.Errorf("failed to encode crates to JSON: %w", err)
	}

	// Rollback file system changes if in no-update mode
	if noUpdateMode && fileSnapshot != nil {
		if rollbackErr := rollbackFileChanges(targetDir, fileSnapshot); rollbackErr != nil {
			logger.Info(lvl, "Warning: failed to rollback file changes: %v", rollbackErr)
		}
	}

	jsonString := string(jsonData)
	logger.Data(lvl, "%s", jsonString)
	return jsonString, nil
}

// GenerateRustBridge accepts inputPath, outputPath, excludePackages, logLevelStr, and includeFuncParams.
func GenerateRustBridge(inputPath, outputPath, excludePackages string, logLevelStr string, includeFuncParams bool) (string, string, error) {
	lvl := logger.ParseLogLevel(logLevelStr)
	logger.Info(lvl, "Generating the Rust bridge file...")

	excludeMap := make(map[string]bool)
	if excludePackages != "" {
		r := csv.NewReader(strings.NewReader(excludePackages))
		records, err := r.Read()
		if err == nil {
			for _, pkg := range records {
				excludeMap[strings.TrimSpace(pkg)] = true
			}
		} else {
			logger.Warn(lvl, "Failed to parse excludePackages as CSV: %v", err)
		}
	}

	if inputPath == "" {
		inputPath = "."
	}

	absInput, err := filepath.Abs(inputPath)
	if err != nil {
		return "", "", fmt.Errorf("failed to canonicalize input path: %w", err)
	}

	targetDir, err := resolveRustProjectDir(absInput)
	if err != nil {
		return "", "", err
	}

	// Resolve expected root src directory
	expectedSrcDir := filepath.Join(targetDir, "src")

	// Resolve output path (default is <targetDir>/src/main.rs)
	if outputPath == "" {
		outputPath = filepath.Join(expectedSrcDir, "main.rs")
	} else if !filepath.IsAbs(outputPath) {
		outputPath, _ = filepath.Abs(outputPath)
	}

	absOutput, err := filepath.Abs(outputPath)
	if err != nil {
		return "", "", fmt.Errorf("failed to canonicalize output path: %w", err)
	}

	// Enforce: bridge file must have root src as its parent folder
	bridgeParent := filepath.Clean(filepath.Dir(absOutput))
	if bridgeParent != filepath.Clean(expectedSrcDir) {
		return "", "", fmt.Errorf("output bridge file %q must have the root src directory %q as its parent folder", absOutput, expectedSrcDir)
	}

	libCrateDir := ""
	if _, err := os.Stat(filepath.Join(targetDir, "src", "lib.rs")); err == nil {
		libCrateDir = targetDir
	}

	// Discover all lib crates under targetDir (generates missing Cargo.toml and lib.rs files).
	allLibCrateDirs := discoverLibCrates(targetDir, libCrateDir, lvl)

	crateName := getCrateName(targetDir)
	if crateName == "" {
		crateName = filepath.Base(targetDir)
		crateName = strings.ReplaceAll(crateName, " ", "_")
		crateName = strings.ReplaceAll(crateName, "-", "_")
	}

	// Ensure root src directory exists
	if err := os.MkdirAll(expectedSrcDir, 0755); err != nil {
		return "", "", fmt.Errorf("failed creating root src directory: %w", err)
	}

	// Gather Rust source files from every discovered lib crate's src/ directory.
	var targetFiles []string
	seenFiles := make(map[string]bool)

	cratesToScan := allLibCrateDirs
	if len(cratesToScan) == 0 {
		cratesToScan = []string{targetDir}
	}

	for _, crateDir := range cratesToScan {
		srcDir := filepath.Join(crateDir, "src")
		if fi, statErr := os.Stat(srcDir); statErr == nil && fi.IsDir() {
			_ = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				absPath, _ := filepath.Abs(path)
				if !d.IsDir() && filepath.Ext(absPath) == ".rs" && filepath.Base(absPath) != "main.rs" && absPath != absOutput && !seenFiles[absPath] {
					seenFiles[absPath] = true
					targetFiles = append(targetFiles, absPath)
					logger.Info(lvl, "  • Found Rust source: %s", absPath)
				}
				return nil
			})
		} else if crateDir == targetDir && filepath.Ext(absInput) == ".rs" {
			// Single-file input that was not yet wrapped in a src/ dir.
			if !seenFiles[absInput] {
				seenFiles[absInput] = true
				targetFiles = append(targetFiles, absInput)
			}
		}
	}

	// Extract functions and metadata from all collected sources.
	// extractRustMetadata resolves module paths relative to the file's owning crate
	// directory. We process each crate separately and merge the results so the
	// module paths (e.g. "core_utils::payments") are always correct.
	// A promoted single-file project has source files directly under targetDir/src
	// but no lib.rs, so discoverLibCrates does not classify targetDir as a lib crate.
	// Treat targetDir as the owning crate in that layout; otherwise these files get
	// collected above but silently skipped before endpoint extraction.
	sourceCrateDirs := allLibCrateDirs
	if len(sourceCrateDirs) == 0 {
		sourceCrateDirs = []string{targetDir}
	}
	var (
		allDynamicImports []string
		allFunctions      []FuncMetaData
		allNeedsStrconv   bool
		endpointStats     rustEndpointScanStats
	)
	importSet := make(map[string]bool)
	allEnums := make(map[string]RustEnumMeta)
	for _, f := range targetFiles {
		owner := ""
		for _, dir := range sourceCrateDirs {
			if strings.HasPrefix(f, filepath.Join(dir, "src")+string(filepath.Separator)) {
				owner = dir
				break
			}
		}
		if owner == "" {
			continue
		}
		cName := getCrateName(owner)
		rel, _ := filepath.Rel(filepath.Join(owner, "src"), f)
		modulePath := cName
		if rel != "lib.rs" && rel != "main.rs" {
			modulePath += "::" + rustModuleIdent(strings.TrimSuffix(filepath.Base(rel), ".rs"))
		}
		bytes, readErr := os.ReadFile(f)
		if readErr == nil {
			for n, e := range collectRustEnumsFromSource(string(bytes), modulePath) {
				allEnums[n] = e
			}
		}
	}

	for _, crateDir := range sourceCrateDirs {
		cName := getCrateName(crateDir)
		if cName == "" {
			cName = filepath.Base(crateDir)
			cName = strings.ReplaceAll(cName, " ", "_")
			cName = strings.ReplaceAll(cName, "-", "_")
		}

		// Collect only the files belonging to this crate.
		var crateFiles []string
		cSrc := filepath.Join(crateDir, "src")
		for _, f := range targetFiles {
			if strings.HasPrefix(f, cSrc+string(filepath.Separator)) || f == cSrc {
				crateFiles = append(crateFiles, f)
			}
		}
		if len(crateFiles) == 0 {
			continue
		}

		imports, fns, ns, crateStats, err := extractRustMetadata(crateDir, cName, crateFiles, excludeMap, lvl, includeFuncParams, allEnums)
		if err != nil {
			return "", "", err
		}
		endpointStats.Found += crateStats.Found
		endpointStats.Exposed += crateStats.Exposed
		endpointStats.SkippedUnsupported += crateStats.SkippedUnsupported
		for _, imp := range imports {
			if !importSet[imp] {
				importSet[imp] = true
				allDynamicImports = append(allDynamicImports, imp)
			}
		}
		allFunctions = append(allFunctions, fns...)
		if ns {
			allNeedsStrconv = true
		}
	}

	skippedEndpoints := endpointStats.Found - endpointStats.Exposed
	logger.Info(lvl, "Rust endpoint scan: found %d public function(s), exposed %d, skipped %d (%d with unsupported parameter types).",
		endpointStats.Found, endpointStats.Exposed, skippedEndpoints, endpointStats.SkippedUnsupported)
	if endpointStats.Exposed == 0 {
		if endpointStats.Found == 0 {
			logger.Warn(lvl, "No public Rust functions were found for bridge generation. The generator considers module-level `pub fn` declarations; use narrower visibility such as `pub(crate)` for internal helpers.")
		} else {
			logger.Warn(lvl, "No Rust endpoints were exposed: all %d detected public function(s) were skipped. See the warnings above for unsupported signatures; use narrower visibility for internal helpers or add a public wrapper with bridge-supported parameters for intended actions.", endpointStats.Found)
		}
	}

	dynamicImports := allDynamicImports
	functions := allFunctions
	needsStrconv := allNeedsStrconv

	// sameDir: the source files are siblings of the bridge inside the same crate
	// (single-file promoted layout — no separate lib sub-crate).
	// In this case Rust requires `mod <stem>;` declarations in the bridge file
	// rather than external-crate `use` statements.  We also need to strip the
	// double-qualified "crateName::stem" import entries down to just "stem" so
	// the generated `use` lines match the inline module path.
	//
	// sameDir only applies when there is exactly one crate and it equals targetDir.
	var mods []string
	sameDir := len(allLibCrateDirs) == 0 || (len(allLibCrateDirs) == 1 && filepath.Clean(allLibCrateDirs[0]) == filepath.Clean(targetDir))
	if sameDir {
		// Collect the stem of every source file that is not lib.rs / main.rs.
		modSet := make(map[string]bool)
		for _, f := range targetFiles {
			relF, _ := filepath.Rel(libCrateDir, f)
			if relF == "src/lib.rs" || relF == "src/main.rs" {
				continue
			}
			stem := rustModuleIdent(strings.TrimSuffix(filepath.Base(f), ".rs"))
			if stem != "" {
				modSet[stem] = true
			}
		}
		for stem := range modSet {
			mods = append(mods, stem)
		}

		// Rewrite imports: replace "crateName::stem" entries with just "stem"
		// so the use lines reference the inline module, not a phantom external crate.
		prefix := crateName + "::"
		var fixedImports []string
		seenImport := make(map[string]bool)
		for _, imp := range dynamicImports {
			fixed := imp
			if strings.HasPrefix(imp, prefix) {
				fixed = strings.TrimPrefix(imp, prefix)
			}
			if !seenImport[fixed] {
				seenImport[fixed] = true
				fixedImports = append(fixedImports, fixed)
			}
		}
		dynamicImports = fixedImports

		// Also fix the CallPrefix on every function: strip the "crateName::" prefix
		// so calls use "stem::" (the inline module path) rather than "crateName::stem::".
		for i := range functions {
			if strings.HasPrefix(functions[i].PackageName, prefix) {
				functions[i].PackageName = strings.TrimPrefix(functions[i].PackageName, prefix)
				functions[i].CallPrefix = functions[i].PackageName + "::"
			}
			for j := range functions[i].Args {
				functions[i].Args[j].EnumPath = strings.TrimPrefix(functions[i].Args[j].EnumPath, "::"+crateName+"::")
			}
		}
	} else {
		// Disambiguate external crates with leading :: to prevent collisions with local glob imports
		for i := range functions {
			if !strings.HasPrefix(functions[i].CallPrefix, "::") && functions[i].CallPrefix != "" {
				functions[i].CallPrefix = "::" + functions[i].CallPrefix
			}
		}
		var disambiguatedImports []string
		for _, imp := range dynamicImports {
			if !strings.HasPrefix(imp, "::") && imp != "" {
				disambiguatedImports = append(disambiguatedImports, "::"+imp)
			} else {
				disambiguatedImports = append(disambiguatedImports, imp)
			}
		}
		dynamicImports = disambiguatedImports
	}

	funcMap := template.FuncMap{
		"add":   func(a, b int) int { return a + b },
		"lower": strings.ToLower,
	}

	tmpl, err := template.New("rust_bridge").Funcs(funcMap).Parse(bridgeTemplate)
	if err != nil {
		return "", "", fmt.Errorf("template initialization error: %w", err)
	}

	outputFile, err := os.Create(absOutput)
	if err != nil {
		return "", "", fmt.Errorf("failed creating bridge file: %w", err)
	}
	defer outputFile.Close()

	wrapperData := TemplateWrapper{
		CrateName:    crateName,
		Mods:         mods,
		Imports:      dynamicImports,
		NeedsStrconv: needsStrconv,
		Functions:    functions,
	}

	if err := tmpl.Execute(outputFile, wrapperData); err != nil {
		outputFile.Close()
		return "", "", fmt.Errorf("template write error: %w", err)
	}
	outputFile.Close()

	// Now that src exists and the bridge file is created, ensure root Cargo.toml exists.
	if err := ensureRootCargo(targetDir, allLibCrateDirs, absOutput, lvl); err != nil {
		return "", "", fmt.Errorf("failed to ensure root Cargo.toml: %w", err)
	}

	logger.Info(lvl, "  • Successfully generated Rust bridge file %s\n", absOutput)
	return targetDir, absOutput, nil
}

// CompileRust compiles the runnable Rust binary and C++ shared library for the specified Rust project folder.
func CompileRust(targetDir, absBridge, binaryName string, logLevelStr string, targetBuilds ...string) error {
	buildSelection := ""
	if len(targetBuilds) > 0 {
		buildSelection = targetBuilds[0]
	}
	return CompileRustWithDependencies(targetDir, absBridge, binaryName, logLevelStr, buildSelection, nil)
}

// CompileRustWithDependencies also installs user-selected Debian package names
// in Rust container builds. Keys are amd64 and aarch64.
func CompileRustWithDependencies(targetDir, absBridge, binaryName, logLevelStr, buildSelection string, aptDependencies map[string][]string) error {
	lvl := logger.ParseLogLevel(logLevelStr)
	architectures, err := internal_utils.ParseBuildArchitectures(buildSelection)
	if err != nil {
		return err
	}
	selected := make(map[string]bool, len(architectures))
	for _, architecture := range architectures {
		selected[architecture] = true
	}

	if targetDir == "" {
		targetDir = "."
	}
	absTargetDir, err := filepath.Abs(targetDir)
	if err != nil {
		return fmt.Errorf("failed to canonicalize targetDir: %w", err)
	}

	resolvedDir, err := resolveRustProjectDir(absTargetDir)
	if err != nil {
		return err
	}
	absTargetDir = resolvedDir

	libCrateDir := ""
	if _, err := os.Stat(filepath.Join(absTargetDir, "src", "lib.rs")); err == nil {
		libCrateDir = absTargetDir
	}

	// Discover all lib crates (generates missing Cargo.toml files for new src dirs).
	allLibCrateDirs := discoverLibCrates(absTargetDir, libCrateDir, lvl)

	// Ensure the root project has a Cargo.toml that lists every lib crate as a
	// path dependency (generate one if absent).
	if absBridge != "" {
		if err := ensureRootCargo(absTargetDir, allLibCrateDirs, absBridge, lvl); err != nil {
			return fmt.Errorf("failed to scaffold root Cargo.toml: %w", err)
		}
	}

	buildDir := absTargetDir

	// Derive crate name from whichever directory we're actually building in.
	// For the root build dir the crate name is the binary package name (from its Cargo.toml);
	// for the library-only dir it's the lib crate name.
	crateName := getCrateName(buildDir)
	if crateName == "" {
		crateName = getCrateName(absTargetDir)
	}

	if binaryName == "" {
		if crateName != "" {
			binaryName = crateName
		} else {
			binaryName = filepath.Base(buildDir)
		}
	}

	dir, file := filepath.Split(binaryName)
	file = strings.ReplaceAll(file, " ", "_")
	binaryName = filepath.Join(dir, file)
	binaryName = strings.TrimSuffix(binaryName, ".so")
	binaryName = strings.TrimSuffix(binaryName, ".dll")

	// Resolve the binary destination. Bare filenames anchor to the build
	// directory; relative paths carrying directory components resolve against
	// the process CWD. The binary is a standalone deliverable — it may land
	// anywhere, so no project containment is enforced.
	binaryName, err = internal_utils.ResolveBinaryOutputPath(binaryName, buildDir)
	if err != nil {
		return err
	}

	logger.Info(lvl, "Compiling Rust package in %s (binary: %s)...", buildDir, binaryName)
	if err := ensureRustCompilerCache(buildDir, lvl); err != nil {
		return fmt.Errorf("prepare Rust build cache: %w", err)
	}
	var artifactFailures []string

	// Build the host architecture only when it was requested.
	nativeSuffix := linuxArchSuffix(runtime.GOARCH)
	if selected[nativeSuffix] {
		// Step 1: cargo build --release
		cmdBuild := rustCommand("cargo", "build", "--release")
		cmdBuild.Dir = buildDir

		var errBuild strings.Builder
		cmdBuild.Stdout = os.Stdout
		cmdBuild.Stderr = &errBuild

		if err := cmdBuild.Run(); err != nil {
			return fmt.Errorf("cargo build failure:\n%s\ninternal error: %w", errBuild.String(), err)
		}

		logger.Info(lvl, "Cargo build completed successfully.\n")
		logger.Info(lvl, "Building for architecture: %s...", nativeSuffix)

		// Locate release executable.
		targetReleaseDir := filepath.Join(buildDir, "target", "release")
		candidateBin := filepath.Join(targetReleaseDir, crateName)

		cliBinNameNative := fmt.Sprintf("%s_%s", binaryName, nativeSuffix)
		cliBinNameDefault := binaryName

		// binaryName is always absolute here (resolved above).
		destNative := cliBinNameNative
		destDefault := cliBinNameDefault

		if _, err := os.Stat(candidateBin); err == nil {
			if err := copyExecutable(candidateBin, destNative); err != nil {
				return fmt.Errorf("failed copying %s binary: %w", nativeSuffix, err)
			}
			_ = copyExecutable(candidateBin, destDefault)
			logger.Info(lvl, "  • Built %s executable: %s", nativeSuffix, destNative)
		} else {
			// No executable was produced — this is expected for library-only crates
			// (lib.rs with no [[bin]] section).  Only log if a binary target was actually
			// declared in Cargo.toml so we don't surface noise for pure library builds.
			if hasBinaryTarget(buildDir) {
				logger.Error(lvl, "Cargo build did not produce expected binary %s: %e", candidateBin, err)
			} else {
				logger.Warn(lvl, "  • Skipping executable copy: %s is a library-only crate (no [[bin]] target)", crateName)
			}
		}

		// Step 2: Build C++ shared library (.so)
		// binaryName is absolute; append the suffix directly.
		libBinNameNative := fmt.Sprintf("%s_%s.so", binaryName, nativeSuffix)
		destLibNative := libBinNameNative

		// Check if cargo already built a cdylib in target/release/
		builtCdylib := filepath.Join(targetReleaseDir, fmt.Sprintf("lib%s.so", crateName))
		if _, err := os.Stat(builtCdylib); err == nil {
			if err := copyExecutable(builtCdylib, destLibNative); err != nil {
				return fmt.Errorf("failed copying shared library: %w", err)
			}
			logger.Info(lvl, "  • Built %s C++ shared library: %s", nativeSuffix, destLibNative)
		} else if absBridge != "" {
			if err := buildRustBridgeLibrary(buildDir, absBridge, allLibCrateDirs, "", "", destLibNative); err != nil {
				logger.Error(lvl, "%s Cargo-managed cdylib compile failed: %v", nativeSuffix, err)
				artifactFailures = append(artifactFailures, fmt.Sprintf("%s shared library: %v", nativeSuffix, err))
			} else {
				_ = os.Chmod(destLibNative, 0755)
				logger.Info(lvl, "  • Built %s C++ shared library with Cargo: %s", nativeSuffix, destLibNative)
			}
		}
	} else {
		logger.Info(lvl, "Skipping unrequested architecture: %s", nativeSuffix)
	}

	// Windows CLI output is independent of the Linux and Android builds. The
	// GNU target can be cross-compiled from Linux when the Rust target and
	// MinGW-w64 linker are installed. Override the linker when needed.
	if selected["windows_amd64"] {
		logger.Info(lvl, "\n\nBuilding for architecture: windows_amd64...")
		const windowsTarget = "x86_64-pc-windows-gnu"
		linker := os.Getenv("CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER")
		if linker == "" {
			linker = "x86_64-w64-mingw32-gcc"
		}
		if _, err := exec.LookPath(linker); err != nil {
			if home, homeErr := os.UserHomeDir(); homeErr == nil {
				candidate := filepath.Join(home, ".local", "opt", "guify-windows-qt", "host-bin", "x86_64-w64-mingw32-gcc")
				if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
					linker = candidate
				}
			}
		}
		// Use the same rustup-managed toolchain that rustCommand("cargo", ...)
		// uses. Fedora may also install a system rustc whose target libraries do
		// not include the Windows GNU target, even after setup_utils installed it
		// into the invoking user's rustup toolchain.
		targetCheck := rustCommand("rustc", "--print", "target-libdir", "--target", windowsTarget)
		// Match Cargo's working directory so rustup applies the same
		// rust-toolchain.toml or directory override during detection.
		targetCheck.Dir = buildDir
		targetLibDirOutput, targetLibErr := targetCheck.Output()
		targetLibDir := strings.TrimSpace(string(targetLibDirOutput))
		targetInstalled := false
		if targetLibErr == nil {
			if info, statErr := os.Stat(targetLibDir); statErr == nil && info.IsDir() {
				targetInstalled = true
			}
		}
		if !targetInstalled {
			if targetLibErr != nil {
				logger.Warn(lvl, "Skipping windows_amd64 Rust build: Rust target %s is unavailable to the project toolchain (rustc target-libdir check failed: %v; output: %q). Install it for the project's active toolchain with rustup target add %s.", windowsTarget, targetLibErr, targetLibDir, windowsTarget)
			} else {
				logger.Warn(lvl, "Skipping windows_amd64 Rust build: Rust target %s standard library directory is missing for the project toolchain: %q. Install it for the project's active toolchain with rustup target add %s.", windowsTarget, targetLibDir, windowsTarget)
			}
		} else if _, err := exec.LookPath(linker); err != nil {
			logger.Warn(lvl, "Skipping windows_amd64 Rust build: linker %q is unavailable (install MinGW-w64 or set CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER).", linker)
		} else {
			cmdWindows := rustCommand("cargo", "build", "--release", "--target", windowsTarget)
			cmdWindows.Dir = buildDir
			cmdWindows.Env = append(os.Environ(), "CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER="+linker)
			var windowsErr strings.Builder
			cmdWindows.Stdout = os.Stdout
			cmdWindows.Stderr = &windowsErr
			if err := cmdWindows.Run(); err != nil {
				return fmt.Errorf("Rust windows_amd64 build failure (install target %s and MinGW-w64 or set CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER):\n%s\ninternal error: %w", windowsTarget, windowsErr.String(), err)
			}
			candidate := filepath.Join(buildDir, "target", windowsTarget, "release", crateName+".exe")
			destination := binaryName + "_windows_amd64.exe"
			if _, err := os.Stat(candidate); err != nil {
				return fmt.Errorf("Windows build succeeded but expected executable was not found at %s: %w", candidate, err)
			}
			if err := copyExecutable(candidate, destination); err != nil {
				return fmt.Errorf("failed copying windows_amd64 executable: %w", err)
			}
			logger.Info(lvl, "  • Built: %s", destination)
		}
	}

	// Build the other Linux architecture when its Rust target is installed.
	crossArch := "amd64"
	if runtime.GOARCH == "amd64" {
		crossArch = "arm64"
	}
	crossSuffix := linuxArchSuffix(crossArch)
	crossTarget := linuxRustTarget(crossArch)
	crossLinker := linuxCrossLinker(crossArch)
	if selected[crossSuffix] {
		cmdCheckTarget := rustCommand("rustup", "target", "list", "--installed")
		installedTargets, targetCheckErr := cmdCheckTarget.Output()
		if targetCheckErr != nil {
			logger.Warn(lvl, "\nSkipping %s Rust build: could not check installed Rust targets (rustup target list --installed failed: %v). Install rustup and run 'rustup target add %s' to enable it.", crossSuffix, targetCheckErr, crossTarget)
		} else if !strings.Contains(string(installedTargets), crossTarget) {
			logger.Warn(lvl, "\nSkipping %s Rust build: Rust target %s is not installed. Run 'rustup target add %s' to enable it.", crossSuffix, crossTarget, crossTarget)
		} else {
			logger.Info(lvl, "\nBuilding for architecture: %s...", crossSuffix)
			cargoArgs := []string{"build", "--release", "--target", crossTarget}
			cmdCross := rustCommand("cargo", cargoArgs...)
			cmdCross.Dir = buildDir
			cmdCross.Env = append(cmdCross.Env, "CARGO_TARGET_"+strings.ToUpper(strings.ReplaceAll(crossTarget, "-", "_"))+"_LINKER="+crossLinker)
			var errCross strings.Builder
			cmdCross.Stdout = os.Stdout
			cmdCross.Stderr = &errCross
			nativeCrossErr := cmdCross.Run()
			if nativeCrossErr == nil {
				crossReleaseDir := filepath.Join(buildDir, "target", crossTarget, "release")

				crossCandidate := filepath.Join(crossReleaseDir, crateName)
				cliBinLinuxCross := fmt.Sprintf("%s_%s", binaryName, crossSuffix)
				if err := copyExecutable(crossCandidate, cliBinLinuxCross); err == nil {
					logger.Info(lvl, "  • Built %s executable: %s", crossSuffix, cliBinLinuxCross)
				}

				// Cross-architecture .so using dependencies produced for that target.
				if absBridge != "" {
					destLibLinuxCross := fmt.Sprintf("%s_%s.so", binaryName, crossSuffix)
					if errLibCross := buildRustBridgeLibrary(buildDir, absBridge, allLibCrateDirs, crossTarget, crossLinker, destLibLinuxCross); errLibCross != nil {
						logger.Error(lvl, "%s cdylib compile failed: %v", crossSuffix, errLibCross)
						artifactFailures = append(artifactFailures, fmt.Sprintf("%s shared library: %v", crossSuffix, errLibCross))
					} else {
						logger.Info(lvl, "  • Built %s C++ shared library: %s", crossSuffix, destLibLinuxCross)
					}
				}
			} else {
				logger.Warn(lvl, "\n%s native Rust cross-build failed using linker %s; retrying in a Debian Bookworm container: %s", crossSuffix, crossLinker, errCross.String())
				archKey := "amd64"
				if strings.HasPrefix(crossTarget, "aarch64-") {
					archKey = "aarch64"
				}
				if containerErr := buildRustCrossContainer(buildDir, absBridge, allLibCrateDirs, crossTarget, aptDependencies[archKey], lvl); containerErr != nil {
					return fmt.Errorf("%s Rust cross-build failed natively (%v) and in the Debian container (%w)", crossSuffix, nativeCrossErr, containerErr)
				}

				crossReleaseDir := filepath.Join(buildDir, "target", crossTarget, "release")
				crossCandidate := filepath.Join(crossReleaseDir, crateName)
				cliBinLinuxCross := fmt.Sprintf("%s_%s", binaryName, crossSuffix)
				if err := copyExecutable(crossCandidate, cliBinLinuxCross); err != nil {
					if hasBinaryTarget(buildDir) {
						return fmt.Errorf("Debian container built %s but copying the executable failed: %w", crossSuffix, err)
					}
				} else {
					logger.Info(lvl, "  • Built %s executable in Debian container: %s", crossSuffix, cliBinLinuxCross)
				}
				if absBridge != "" {
					containerCdylib := filepath.Join(buildDir, "target", crossTarget, "release", "libguify_cross_bridge.so")
					destLibLinuxCross := fmt.Sprintf("%s_%s.so", binaryName, crossSuffix)
					if err := copyExecutable(containerCdylib, destLibLinuxCross); err != nil {
						return fmt.Errorf("Debian container built %s but copying the shared library failed: %w", crossSuffix, err)
					}
					logger.Info(lvl, "  • Built %s C++ shared library in Debian container: %s", crossSuffix, destLibLinuxCross)
				}
			}
		}
	} else {
		logger.Info(lvl, "Skipping unrequested architecture: %s", crossSuffix)
	}

	// Step 3: Attempt Android AArch64 (Termux) build
	if !selected["android_aarch64"] {
		logger.Info(lvl, "Skipping unrequested architecture: android_aarch64")
	} else if runtime.GOARCH == "arm64" {
		logger.Info(lvl, "\nBuilding android_aarch64 Rust binary in an ARM64 Debian Bookworm container...")
		if err := buildAndroidRustContainer(buildDir, crateName, binaryName, aptDependencies["aarch64"], lvl); err != nil {
			return fmt.Errorf("Android Rust build failed in ARM64 Debian container: %w", err)
		}
	} else {
		cmdCheckAndroidTarget := rustCommand("rustup", "target", "list")
		androidTargetInstalled := false
		if out, err := cmdCheckAndroidTarget.Output(); err == nil && strings.Contains(string(out), "aarch64-linux-android (installed)") {
			androidTargetInstalled = true
		}

		if androidTargetInstalled {
			linker := findAndroidAArch64Linker()
			hasCargoNdk := false
			if _, err := exec.LookPath("cargo-ndk"); err == nil {
				hasCargoNdk = true
			}

			if linker != "" || hasCargoNdk {
				logger.Info(lvl, "\nBuilding for architecture: android_aarch64...")
				cxx := androidCXXForLinker(linker)
				rustLinker := linker
				if linker != "" {
					var linkerErr error
					rustLinker, linkerErr = androidLinkerWithCXXRuntime(buildDir, linker)
					if linkerErr != nil {
						return fmt.Errorf("prepare Android linker: %w", linkerErr)
					}
				}
				var cmdAndroid *exec.Cmd
				if hasCargoNdk && linker == "" {
					cmdAndroid = rustCommand("cargo", "ndk", "-t", "aarch64-linux-android", "build", "--release")
				} else {
					cmdAndroid = rustCommand("cargo", "build", "--release", "--target", "aarch64-linux-android")
				}
				cmdAndroid.Dir = buildDir
				if linker != "" {
					cmdAndroid.Env = replaceEnv(cmdAndroid.Env, "CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER", rustLinker)
					cmdAndroid.Env = replaceEnv(cmdAndroid.Env, "CC_aarch64-linux-android", linker)
					cmdAndroid.Env = replaceEnv(cmdAndroid.Env, "CC_aarch64_linux_android", linker)
				}
				if cxx != "" {
					cmdAndroid.Env = replaceEnv(cmdAndroid.Env, "CXX_aarch64-linux-android", cxx)
					cmdAndroid.Env = replaceEnv(cmdAndroid.Env, "CXX_aarch64_linux_android", cxx)
				}
				var errAndroid strings.Builder
				cmdAndroid.Stdout = os.Stdout
				cmdAndroid.Stderr = &errAndroid

				if err := cmdAndroid.Run(); err == nil {
					androidReleaseDir := filepath.Join(buildDir, "target", "aarch64-linux-android", "release")
					androidCandidate := filepath.Join(androidReleaseDir, crateName)
					cliBinAndroidAArch64 := fmt.Sprintf("%s_android_aarch64", binaryName)
					if err := copyExecutable(androidCandidate, cliBinAndroidAArch64); err == nil {
						_ = os.Chmod(cliBinAndroidAArch64, 0755)
						logger.Info(lvl, "  • Built Android AArch64 executable: %s", cliBinAndroidAArch64)
					} else if hasBinaryTarget(buildDir) {
						artifactFailures = append(artifactFailures, fmt.Sprintf("android_aarch64 executable: copy failed: %v", err))
					}
				} else {
					logger.Error(lvl, "cargo android_aarch64 build failed: %s", errAndroid.String())
					artifactFailures = append(artifactFailures, fmt.Sprintf("android_aarch64 executable: %v\n%s", err, errAndroid.String()))
				}
			} else {
				logger.Warn(lvl, "\nSkipping android_aarch64 build for Rust: Android NDK linker (aarch64-linux-android*-clang) not found. Set ANDROID_NDK_HOME, CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER, or run 'cargo install cargo-ndk' to compile Android Termux binaries.")
			}
		} else {
			logger.Warn(lvl, "\nSkipping android_aarch64 build for Rust: target aarch64-linux-android is not installed. Run 'rustup target add aarch64-linux-android' to enable.")
		}
	}

	if len(artifactFailures) != 0 {
		return fmt.Errorf("Rust compilation completed with requested deliverable failures:\n- %s", strings.Join(artifactFailures, "\n- "))
	}
	logger.Info(lvl, "Successfully compiled Rust deliverables in %s.", buildDir)
	return nil
}

// ensureRustCompilerCache clears Cargo artifacts when the active rustc
// fingerprint changes. rustc's crate metadata is compiler-version-specific,
// and the bridge cdylib path consumes Cargo's .rlib files directly.
func ensureRustCompilerCache(projectDir string, logLevel logger.LogLevel) error {
	versionCmd := rustCommand("rustc", "-Vv")
	versionCmd.Dir = projectDir
	versionOutput, err := versionCmd.Output()
	if err != nil {
		return fmt.Errorf("read active rustc version: %w", err)
	}
	version := strings.TrimSpace(string(versionOutput))
	targetDir := filepath.Join(projectDir, "target")
	markerPath := filepath.Join(targetDir, ".guify_rustc_toolchain_version")
	previous, readErr := os.ReadFile(markerPath)
	if readErr == nil && strings.TrimSpace(string(previous)) == version {
		return nil
	}
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("read Rust toolchain cache marker: %w", readErr)
	}

	if _, statErr := os.Stat(targetDir); statErr == nil {
		logger.Info(logLevel, "Rust compiler changed or has no cache record; rebuilding Cargo artifacts for the active toolchain.")
		cleanCmd := rustCommand("cargo", "clean")
		cleanCmd.Dir = projectDir
		var cleanOutput strings.Builder
		cleanCmd.Stdout = &cleanOutput
		cleanCmd.Stderr = &cleanOutput
		if err := cleanCmd.Run(); err != nil {
			return fmt.Errorf("clean artifacts built by a different or unknown Rust compiler: %w: %s", err, cleanOutput.String())
		}
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("inspect Rust target directory: %w", statErr)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("create Rust target directory: %w", err)
	}
	if err := os.WriteFile(markerPath, []byte(version+"\n"), 0o644); err != nil {
		return fmt.Errorf("record active Rust compiler version: %w", err)
	}
	return nil
}

func androidCXXForLinker(linker string) string {
	if linker == "" {
		return ""
	}
	if strings.HasSuffix(linker, "clang") {
		candidate := linker + "++"
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if path, err := exec.LookPath("aarch64-linux-android-clang++"); err == nil {
		return path
	}
	return ""
}

func androidLinkerWithCXXRuntime(projectDir, linker string) (string, error) {
	wrapper := filepath.Join(projectDir, "target", "guify-android-linker")
	if err := os.MkdirAll(filepath.Dir(wrapper), 0o755); err != nil {
		return "", fmt.Errorf("create Android linker wrapper directory: %w", err)
	}
	quotedLinker := "'" + strings.ReplaceAll(linker, "'", "'\\''") + "'"
	contents := "#!/bin/sh\nexec " + quotedLinker + " \"$@\" -lc++abi\n"
	if err := os.WriteFile(wrapper, []byte(contents), 0o755); err != nil {
		return "", fmt.Errorf("write Android linker wrapper: %w", err)
	}
	if err := os.Chmod(wrapper, 0o755); err != nil {
		return "", fmt.Errorf("make Android linker wrapper executable: %w", err)
	}
	return wrapper, nil
}

// findAndroidAArch64Linker attempts to locate a suitable linker for aarch64-linux-android.
// It checks environment variables, PATH, and standard Android NDK installations.
func findAndroidAArch64Linker() string {
	// 1. Check explicit environment override
	if envLinker := os.Getenv("CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER"); envLinker != "" {
		if _, err := exec.LookPath(envLinker); err == nil {
			return envLinker
		}
		if _, err := os.Stat(envLinker); err == nil {
			return envLinker
		}
	}

	// 2. Check PATH for aarch64-linux-android*-clang binaries
	if p, err := exec.LookPath("aarch64-linux-android-clang"); err == nil {
		return p
	}

	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		matches, err := filepath.Glob(filepath.Join(dir, "aarch64-linux-android*-clang"))
		if err == nil && len(matches) > 0 {
			sort.Sort(sort.Reverse(sort.StringSlice(matches)))
			for _, m := range matches {
				if !strings.HasSuffix(m, "++") {
					return m
				}
			}
		}
	}

	// 3. Check NDK environment variables and standard locations
	var candidateNdkDirs []string
	if ndk := os.Getenv("ANDROID_NDK_HOME"); ndk != "" {
		candidateNdkDirs = append(candidateNdkDirs, ndk)
	}
	if ndk := os.Getenv("ANDROID_NDK_ROOT"); ndk != "" {
		candidateNdkDirs = append(candidateNdkDirs, ndk)
	}
	if ndk := os.Getenv("NDK_HOME"); ndk != "" {
		candidateNdkDirs = append(candidateNdkDirs, ndk)
	}
	if sdk := os.Getenv("ANDROID_HOME"); sdk != "" {
		ndkGlob := filepath.Join(sdk, "ndk", "*")
		if matches, err := filepath.Glob(ndkGlob); err == nil {
			candidateNdkDirs = append(candidateNdkDirs, matches...)
		}
		candidateNdkDirs = append(candidateNdkDirs, filepath.Join(sdk, "ndk-bundle"))
	}

	homeDir, _ := os.UserHomeDir()
	if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
		if usr, err := user.Lookup(sudoUser); err == nil {
			homeDir = usr.HomeDir
		}
	}
	if homeDir != "" {
		candidateNdkDirs = append(candidateNdkDirs,
			filepath.Join(homeDir, "Android", "Sdk", "ndk-bundle"),
		)
		if matches, err := filepath.Glob(filepath.Join(homeDir, "Android", "Sdk", "ndk", "*")); err == nil {
			candidateNdkDirs = append(candidateNdkDirs, matches...)
		}
	}
	candidateNdkDirs = append(candidateNdkDirs,
		"/opt/android-ndk",
		"/usr/lib/android-ndk",
	)

	for _, ndkDir := range candidateNdkDirs {
		llvmBinGlob := filepath.Join(ndkDir, "toolchains", "llvm", "prebuilt", "*", "bin", "aarch64-linux-android*-clang")
		if matches, err := filepath.Glob(llvmBinGlob); err == nil && len(matches) > 0 {
			sort.Sort(sort.Reverse(sort.StringSlice(matches)))
			for _, m := range matches {
				if !strings.HasSuffix(m, "++") {
					return m
				}
			}
		}
	}

	return ""
}

// autoGenMarker is the substring used in all auto-generated files to identify them
const autoGenMarker = "Auto-generated and maintained by guify_my_script"

// fileHasAutoGenMarker checks if a file contains the auto-generation marker comment
func fileHasAutoGenMarker(filePath string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), autoGenMarker)
}

// shouldRegenerateFile returns true if the file does not exist OR if it exists and has the auto-gen marker
func shouldRegenerateFile(filePath string) bool {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return true // File doesn't exist, should create it
	}
	return fileHasAutoGenMarker(filePath) // File exists, regenerate only if it has marker
}

// resolveRustProjectDir resolves the directory to operate on as the root project directory.
// When path is a directory, it is strictly treated as the project root and will not
// descend into subdirectories. If path points into a src directory or file, its parent
// project root is resolved. If path cannot be made the root project directory, an error is returned.
func resolveRustProjectDir(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("input target path does not exist: %w", err)
	}

	var candidate string
	if fi.IsDir() {
		if filepath.Base(path) == "src" {
			candidate = filepath.Dir(path)
		} else {
			candidate = path
		}
	} else {
		dir := filepath.Dir(path)
		if filepath.Base(dir) == "src" {
			candidate = filepath.Dir(dir)
		} else {
			candidate = dir
		}
	}

	candidateFi, err := os.Stat(candidate)
	if err != nil {
		return "", fmt.Errorf("failed to access resolved root project directory %q: %w", candidate, err)
	}
	if !candidateFi.IsDir() {
		return "", fmt.Errorf("resolved root project path %q is not a directory", candidate)
	}

	return candidate, nil
}

// findRlibInDir returns the newest Cargo rlib named for a crate anywhere under
// dir. Cargo may place path-dependency artifacts in release/deps or in nested
// release/build/<crate>/<fingerprint>/out directories.
func findRlibInDir(dir, name string) string {
	var best string
	var bestTime int64
	if dir == "" {
		return ""
	}
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		base := entry.Name()
		if base != fmt.Sprintf("lib%s.rlib", name) && !strings.HasPrefix(base, "lib"+name+"-") {
			return nil
		}
		if !strings.HasSuffix(base, ".rlib") {
			return nil
		}
		if info, err := entry.Info(); err == nil && info.ModTime().UnixNano() > bestTime {
			bestTime = info.ModTime().UnixNano()
			best = path
		}
		return nil
	})
	if best != "" {
		return best
	}
	return ""
}

// ensureRootCargo creates a Cargo.toml at rootDir if one does not already exist.
// The generated manifest declares a binary target pointing at absBridge and adds
// every entry in absLibCrateDirs as a path dependency so `cargo build` can resolve
// all of them. Entries whose resolved path equals rootDir are treated as the same
// crate and are omitted from [dependencies] to avoid a cyclic self-reference.
//
// Generated layout (rootDir = rust_test_script, two lib crates):
//
//	[package]
//	name = "rust_test_script"
//	version = "0.1.0"
//	edition = "2021"
//
//	[[bin]]
//	name = "rust_test_script"
//	path = "src/rust_test_script_bridge.rs"
//
//	[dependencies]
//	core_utils  = { path = "core_utils" }
//	extra_utils = { path = "extra_utils" }
func ensureRootCargo(rootDir string, absLibCrateDirs []string, absBridge string, lvl logger.LogLevel) error {
	cargoPath := filepath.Join(rootDir, "Cargo.toml")

	// Only regenerate if file doesn't exist OR if it has the auto-gen marker
	if !shouldRegenerateFile(cargoPath) {
		logger.Info(lvl, "  • Keeping existing Cargo.toml at %s (auto-generation disabled by removing marker comment)", cargoPath)
		return nil
	}

	alreadyExisted := false
	if _, err := os.Stat(cargoPath); err == nil {
		alreadyExisted = true
	}

	pkgName := filepath.Base(rootDir)
	pkgName = strings.ReplaceAll(pkgName, " ", "_")
	pkgName = strings.ReplaceAll(pkgName, "-", "_")

	// Path of bridge file relative to rootDir (e.g. "src/rust_test_script_bridge.rs")
	bridgeRel, err := filepath.Rel(rootDir, absBridge)
	if err != nil {
		return fmt.Errorf("cannot compute relative path from %s to %s: %w", rootDir, absBridge, err)
	}
	bridgeRel = filepath.ToSlash(bridgeRel)

	// Build [dependencies] entries, one per lib crate dir that is not rootDir itself.
	type depEntry struct{ name, relPath string }
	var deps []depEntry
	seen := make(map[string]bool)

	for _, absLibCrateDir := range absLibCrateDirs {
		// Skip self-references (same-dir / single-file-promoted layout).
		if filepath.Clean(absLibCrateDir) == filepath.Clean(rootDir) {
			continue
		}

		libCrateRel, err := filepath.Rel(rootDir, absLibCrateDir)
		if err != nil {
			return fmt.Errorf("cannot compute relative path from %s to %s: %w", rootDir, absLibCrateDir, err)
		}
		libCrateRel = filepath.ToSlash(libCrateRel)

		libCrateName := getCrateName(absLibCrateDir)
		if libCrateName == "" {
			libCrateName = filepath.Base(absLibCrateDir)
			libCrateName = strings.ReplaceAll(libCrateName, "-", "_")
		}

		if !seen[libCrateName] {
			seen[libCrateName] = true
			deps = append(deps, depEntry{name: libCrateName, relPath: libCrateRel})
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`# Auto-generated and maintained by guify_my_script. To keep manual changes and disable auto-generation, remove this line.
[package]
name = "%s"
version = "0.1.0"
edition = "2021"

[[bin]]
name = "%s"
path = "%s"
`, pkgName, pkgName, bridgeRel))

	if len(deps) > 0 {
		sb.WriteString("\n[dependencies]\n")
		for _, dep := range deps {
			sb.WriteString(fmt.Sprintf("%s = { path = \"%s\" }\n", dep.name, dep.relPath))
		}
	}

	if err := os.WriteFile(cargoPath, []byte(sb.String()), 0644); err != nil {
		return fmt.Errorf("failed writing Cargo.toml: %w", err)
	}
	if alreadyExisted {
		logger.Info(lvl, "  • Updated auto-generated Cargo.toml at %s", cargoPath)
	} else {
		logger.Info(lvl, "  • Generated root Cargo.toml at %s", cargoPath)
	}
	return nil
}

// discoverLibCrates scans all immediate subdirectories of rootDir for Rust source
// folders that are not already the known libCrateDir. A subdirectory qualifies when
// it contains at least one .rs file under a src/ sub-folder. For each qualifying
// directory that is missing a Cargo.toml, a minimal library manifest is generated
// so the crate can be consumed as a path dependency.
//
// The function returns a deduplicated, sorted slice of absolute paths to every lib
// crate found (including absLibCrateDir itself when it is non-empty and valid).
func discoverLibCrates(rootDir, absLibCrateDir string, lvl logger.LogLevel) []string {
	seen := make(map[string]bool)
	var result []string

	addCrate := func(dir string) {
		clean := filepath.Clean(dir)
		if !seen[clean] {
			seen[clean] = true
			result = append(result, clean)
		}
	}

	// Always include the primary lib crate when provided.
	if absLibCrateDir != "" {
		if _, err := os.Stat(absLibCrateDir); err == nil {
			addCrate(absLibCrateDir)
		}
	}

	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return result
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sub := filepath.Join(rootDir, entry.Name())

		// Skip the bridge output dir itself (same as rootDir or already added).
		if filepath.Clean(sub) == filepath.Clean(rootDir) {
			continue
		}

		// A qualifying lib crate must have at least one .rs file under src/.
		srcDir := filepath.Join(sub, "src")
		hasRust := false
		_ = filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if !d.IsDir() && strings.HasSuffix(p, ".rs") {
				hasRust = true
				return filepath.SkipAll
			}
			return nil
		})
		if !hasRust {
			continue
		}

		// Generate Cargo.toml if one does not exist OR if existing file has marker
		cargoPath := filepath.Join(sub, "Cargo.toml")
		if shouldRegenerateFile(cargoPath) {
			alreadyExisted := false
			if _, err := os.Stat(cargoPath); err == nil {
				alreadyExisted = true
			}
			crateName := filepath.Base(sub)
			crateName = strings.ReplaceAll(crateName, " ", "_")
			crateName = strings.ReplaceAll(crateName, "-", "_")
			contents := fmt.Sprintf(`# Auto-generated and maintained by guify_my_script. To keep manual changes and disable auto-generation, remove this line.
[package]
name = "%s"
version = "0.1.0"
edition = "2021"

[lib]
name = "%s"
path = "src/lib.rs"
`, crateName, crateName)
			if writeErr := os.WriteFile(cargoPath, []byte(contents), 0644); writeErr == nil {
				if alreadyExisted {
					logger.Info(lvl, "  • Updated auto-generated Cargo.toml for discovered crate: %s", sub)
				} else {
					logger.Info(lvl, "  • Generated Cargo.toml for discovered crate: %s", sub)
				}
			} else {
				logger.Info(lvl, "  • Warning: could not generate Cargo.toml for %s: %v", sub, writeErr)
			}
		} else {
			logger.Info(lvl, "  • Keeping existing Cargo.toml for %s (auto-generation disabled by removing marker comment)", sub)
		}

		// Generate src/lib.rs if one does not exist but other .rs files do.
		generateLibRS(srcDir, sub, lvl)

		addCrate(sub)
	}

	return result
}

// generateLibRS creates a src/lib.rs module router when one is missing but sibling
// .rs files exist. The generated file declares each sibling as a public module and
// re-exports all of its public items via `pub use <module>::*;`, giving consumers
// flat access to the crate's entire public API.
func generateLibRS(srcDir, crateDir string, lvl logger.LogLevel) {
	libRS := filepath.Join(srcDir, "lib.rs")

	// Only regenerate if file doesn't exist OR if it has the auto-gen marker
	if !shouldRegenerateFile(libRS) {
		logger.Info(lvl, "  • Keeping existing lib.rs for %s (auto-generation disabled by removing marker comment)", crateDir)
		return
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		logger.Info(lvl, "  • Warning: could not read %s for lib.rs generation: %v", srcDir, err)
		return
	}

	// Collect sibling .rs files (top-level only), excluding entry points.
	var modules []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".rs") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".rs")
		if name == "lib" || name == "main" {
			continue
		}
		modules = append(modules, name)
	}

	if len(modules) == 0 {
		return
	}

	sort.Strings(modules)

	var sb strings.Builder
	sb.WriteString("// Auto-generated and maintained by guify_my_script. To keep manual changes and disable auto-generation, remove this line.\n\n")

	// Module declarations.
	for _, m := range modules {
		fileName := m + ".rs"
		if rustModuleIdent(m) != m {
			sb.WriteString(fmt.Sprintf("#[path = %q]\npub mod %s;\n", fileName, rustModuleIdent(m)))
		} else {
			sb.WriteString(fmt.Sprintf("pub mod %s;\n", rustModuleIdent(m)))
		}
	}

	sb.WriteString("\n")

	// Re-exports for flat access.
	for _, m := range modules {
		sb.WriteString(fmt.Sprintf("pub use %s::*;\n", rustModuleIdent(m)))
	}

	alreadyExisted := false
	if _, err := os.Stat(libRS); err == nil {
		alreadyExisted = true
	}

	if writeErr := os.WriteFile(libRS, []byte(sb.String()), 0644); writeErr == nil {
		if alreadyExisted {
			logger.Info(lvl, "  • Updated auto-generated lib.rs module router for: %s", crateDir)
		} else {
			logger.Info(lvl, "  • Generated lib.rs module router for: %s", crateDir)
		}
	} else {
		logger.Info(lvl, "  • Warning: could not generate lib.rs for %s: %v", crateDir, writeErr)
	}
}

// rustModuleIdent maps a Rust source filename stem to the identifier used to
// declare that module. Hyphens are valid in filenames but not Rust identifiers.
func rustModuleIdent(stem string) string {
	return strings.ReplaceAll(stem, "-", "_")
}

// hasBinaryTarget returns true if the Cargo.toml in dir declares a [[bin]] section
// or if the project has a src/main.rs (the implicit binary convention).
func hasBinaryTarget(dir string) bool {
	// Implicit: src/main.rs present means a binary target exists
	if _, err := os.Stat(filepath.Join(dir, "src", "main.rs")); err == nil {
		return true
	}
	// Explicit: [[bin]] table in Cargo.toml
	data, err := os.ReadFile(filepath.Join(dir, "Cargo.toml"))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "[[bin]]")
}

// getCrateName parses Cargo.toml to extract the crate name
func getCrateName(targetDir string) string {
	cargoPath := filepath.Join(targetDir, "Cargo.toml")
	data, err := os.ReadFile(cargoPath)
	if err != nil {
		return ""
	}

	re := regexp.MustCompile(`(?m)^\s*name\s*=\s*["']([^"']+)["']`)
	matches := re.FindStringSubmatch(string(data))
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// extractRustMetadata scans Rust source files to extract functions, types, and parameters
func extractRustMetadata(targetDir, crateName string, targetFiles []string, excludeMap map[string]bool, lvl logger.LogLevel, includeFuncParams bool, externalEnums ...map[string]RustEnumMeta) ([]string, []FuncMetaData, bool, rustEndpointScanStats, error) {
	var functions []FuncMetaData
	var scanStats rustEndpointScanStats
	importMap := make(map[string]bool)
	needsStrconv := false
	seenBashNames := make(map[string]string) // bashName → "crate::GoName" of first occurrence

	if crateName != "" {
		importMap[crateName] = true
	}
	enums := make(map[string]RustEnumMeta)
	if len(externalEnums) > 0 {
		for n, e := range externalEnums[0] {
			enums[n] = e
		}
	}
	for _, fileToParse := range targetFiles {
		contentBytes, err := os.ReadFile(fileToParse)
		if err != nil {
			continue
		}
		relPath, _ := filepath.Rel(targetDir, fileToParse)
		modulePath := crateName
		if relPath != "src/lib.rs" && relPath != "src/main.rs" && !strings.HasPrefix(relPath, "..") {
			modulePath = fmt.Sprintf("%s::%s", crateName, rustModuleIdent(strings.TrimSuffix(filepath.Base(relPath), ".rs")))
		}
		for name, meta := range collectRustEnumsFromSource(string(contentBytes), modulePath) {
			enums[name] = meta
		}
	}

	for _, fileToParse := range targetFiles {
		contentBytes, err := os.ReadFile(fileToParse)
		if err != nil {
			continue
		}

		relPath, _ := filepath.Rel(targetDir, fileToParse)
		modulePath := crateName
		if relPath != "src/lib.rs" && relPath != "src/main.rs" && !strings.HasPrefix(relPath, "..") {
			cleanMod := rustModuleIdent(strings.TrimSuffix(filepath.Base(relPath), ".rs"))
			modulePath = fmt.Sprintf("%s::%s", crateName, cleanMod)
		}

		if excludeMap != nil && (excludeMap[modulePath] || excludeMap[crateName]) {
			logger.Info(lvl, "  • Skipping excluded module path: %s", modulePath)
			continue
		}

		parsedFns, fileStats := parseRustFunctionsWithEnumsAndStats(string(contentBytes), modulePath, includeFuncParams, enums, lvl)
		scanStats.Found += fileStats.Found
		scanStats.Exposed += fileStats.Exposed
		scanStats.SkippedUnsupported += fileStats.SkippedUnsupported
		for _, fn := range parsedFns {
			// Duplicate endpoint name guard: two public functions that share the same
			// bash_name would produce colliding extern "C" and CLI match entries.
			qualifiedName := fmt.Sprintf("%s::%s", fn.PackageName, fn.RustName)
			if firstSeen, collision := seenBashNames[fn.BashName]; collision {
				return nil, nil, false, scanStats, fmt.Errorf(
					"duplicate endpoint name %q: %s and %s both map to the same CLI/export name — rename one of the exported functions to resolve the collision",
					fn.BashName, firstSeen, qualifiedName,
				)
			}
			seenBashNames[fn.BashName] = qualifiedName

			functions = append(functions, fn)
			importMap[fn.PackageName] = true
			for _, arg := range fn.Args {
				if arg.Type == "bool" || arg.Type == "int" || arg.Type == "float" || arg.Type == "*bool" {
					needsStrconv = true
				}
			}
		}
	}

	var dynamicImports []string
	for imp := range importMap {
		if imp != "" {
			dynamicImports = append(dynamicImports, imp)
		}
	}

	return dynamicImports, functions, needsStrconv, scanStats, nil
}

func collectRustEnumsFromSource(code, modulePath string) map[string]RustEnumMeta {
	cleaned := removeComments(code)
	re := regexp.MustCompile(`(?s)\b(?:pub\s+)?enum\s+([A-Za-z_][A-Za-z0-9_]*)\s*\{([^}]*)\}`)
	out := make(map[string]RustEnumMeta)
	for _, match := range re.FindAllStringSubmatch(cleaned, -1) {
		var variants []string
		valid := true
		for _, part := range splitBalanced(match[2], ',') {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			part = regexp.MustCompile(`(?m)^\s*#\[[^]]*\]\s*`).ReplaceAllString(part, "")
			variant := strings.TrimSpace(strings.SplitN(part, "=", 2)[0])
			if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(variant) {
				valid = false
				break
			}
			variants = append(variants, variant)
		}
		if valid && len(variants) > 0 {
			out[match[1]] = RustEnumMeta{Path: "::" + modulePath + "::" + match[1], Variants: variants}
		}
	}
	return out
}

// parseRustFunctions extracts public functions from Rust code text
func parseRustFunctions(code, packageName string, includeFuncParams bool) []FuncMetaData {
	return parseRustFunctionsWithEnums(code, packageName, includeFuncParams, collectRustEnumsFromSource(code, packageName))
}

func parseRustFunctionsWithEnums(code, packageName string, includeFuncParams bool, enums map[string]RustEnumMeta, logLevels ...logger.LogLevel) []FuncMetaData {
	logLevel := logger.LevelNone
	if len(logLevels) > 0 {
		logLevel = logLevels[0]
	}
	functions, _ := parseRustFunctionsWithEnumsAndStats(code, packageName, includeFuncParams, enums, logLevel)
	return functions
}

func parseRustFunctionsWithEnumsAndStats(code, packageName string, includeFuncParams bool, enums map[string]RustEnumMeta, logLevel logger.LogLevel) ([]FuncMetaData, rustEndpointScanStats) {
	var results []FuncMetaData
	var stats rustEndpointScanStats

	// Pre-process code: remove line & block comments while ignoring inside strings
	cleaned := removeComments(code)

	// Regex to identify tests block and strip it
	cleaned = stripTestModules(cleaned)

	// Strip impl blocks so struct methods are not parsed as standalone functions
	cleaned = stripImplBlocks(cleaned)

	// Regex for public function declarations
	// Matches: pub fn name(args) [-> ret]
	fnRegex := regexp.MustCompile(`(?s)\bpub\s+(?:async\s+|unsafe\s+|extern\s+"[^"]+"\s+)*fn\s+([A-Za-z0-9_]+)\s*\((.*?)\)(?:\s*->\s*([^{;]+))?`)

	matches := fnRegex.FindAllStringSubmatch(cleaned, -1)
	for _, m := range matches {
		fnName := strings.TrimSpace(m[1])
		if fnName == "main" || fnName == "test" || strings.HasPrefix(fnName, "_") {
			continue
		}
		stats.Found++

		rawParams := strings.TrimSpace(m[2])
		rawReturn := strings.TrimSpace(m[3])

		hasErrorReturn := strings.Contains(rawReturn, "Result") || strings.Contains(rawReturn, "Error")
		returnCount := 0
		if rawReturn != "" && rawReturn != "()" {
			returnCount = 1
		}

		args, hasUnsupported, hasFunc := parseRustParameters(rawParams)
		hasUnsupported = false
		var unsupportedArgs []string
		for i := range args {
			if args[i].Type == "string" {
				if enumMeta, ok := enums[args[i].RawType]; ok {
					args[i].Type = "enum"
					args[i].EnumPath = enumMeta.Path
					args[i].EnumVariants = enumMeta.Variants
					continue
				}
			}
			if _, _, ok := classifyRustType(args[i].RawType); !ok {
				hasUnsupported = true
				unsupportedArgs = append(unsupportedArgs, fmt.Sprintf("%s: %s", args[i].Name, args[i].RawType))
			}
		}
		if hasUnsupported || (hasFunc && !includeFuncParams) {
			if hasUnsupported {
				stats.SkippedUnsupported++
				logger.Warn(logLevel, "Rust public function %s::%s was not exposed because it has unsupported parameter type(s): %s. If this is an internal helper, consider narrowing its visibility (for example, to pub(crate)). If it should be an action, add a public wrapper with bridge-supported parameters such as strings, booleans, integers, or floats.", packageName, fnName, strings.Join(unsupportedArgs, ", "))
			}
			continue
		}

		// Calculate BashName and GoName
		bashName := strings.ToLower(strings.Join(internal_utils.SplitCamelCase(fnName), "_"))
		if strings.HasPrefix(bashName, "rust_") {
			bashName = strings.TrimPrefix(bashName, "rust_")
		}

		// GoName is PascalCase
		goName := toPascalCase(fnName)
		if goName == "" {
			goName = fnName
		}

		callPrefix := ""
		if packageName != "" {
			callPrefix = packageName + "::"
		}

		results = append(results, FuncMetaData{
			RustName:       fnName,
			GoName:         goName,
			BashName:       bashName,
			PackageName:    packageName,
			HasErrorReturn: hasErrorReturn,
			ReturnCount:    returnCount,
			Args:           args,
			CallPrefix:     callPrefix,
		})
		stats.Exposed++
	}

	return results, stats
}

// parseRustParameters parses parameter list e.g. "username: &str, age: u8, status: &str"
func parseRustParameters(raw string) ([]ArgMetaData, bool, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, false, false
	}

	var args []ArgMetaData
	hasUnsupported := false
	hasFunc := false

	parts := splitBalanced(raw, ',')
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "self" || p == "&self" || p == "&mut self" ||
			strings.HasPrefix(p, "self:") || strings.HasPrefix(p, "&self:") || strings.HasPrefix(p, "&mut self:") {
			return nil, true, false
		}

		colonIdx := strings.Index(p, ":")
		if colonIdx == -1 {
			continue
		}

		name := strings.TrimSpace(p[:colonIdx])
		typeStr := strings.TrimSpace(p[colonIdx+1:])

		// Check for function parameter types e.g. F: Fn() or impl Fn()
		if strings.Contains(typeStr, "Fn(") || strings.Contains(typeStr, "FnMut(") || strings.Contains(typeStr, "FnOnce(") {
			hasFunc = true
		}

		typeCat, rawType, ok := classifyRustType(typeStr)
		if !ok {
			hasUnsupported = true
		}

		args = append(args, ArgMetaData{
			Name:     name,
			Type:     typeCat,
			RawType:  rawType,
			CastType: "",
		})
	}

	return args, hasUnsupported, hasFunc
}

// classifyRustType maps a Rust type string to an interoperable category
func classifyRustType(typeStr string) (category string, rawType string, ok bool) {
	clean := strings.TrimSpace(typeStr)

	// String types
	if clean == "&str" || clean == "&'static str" || clean == "& 'static str" || clean == "&'a str" || clean == "String" || clean == "&String" {
		return "string", clean, true
	}
	if clean == "&Path" || clean == "&std::path::Path" || clean == "PathBuf" || clean == "std::path::PathBuf" || clean == "&PathBuf" || clean == "&std::path::PathBuf" {
		return "string", clean, true
	}

	// Boolean types
	if clean == "bool" {
		return "bool", "bool", true
	}
	if clean == "Option<bool>" || clean == "Option < bool >" {
		return "*bool", "Option<bool>", true
	}
	if clean == "Option<String>" || clean == "Option < String >" {
		return "*string", "Option<String>", true
	}
	if clean == "Option<&str>" || clean == "Option < &str >" {
		return "*string", "Option<&str>", true
	}

	// Integer types
	switch clean {
	case "i8", "i16", "i32", "i64", "isize", "u8", "u16", "u32", "u64", "usize":
		return "int", clean, true
	}

	// Float types
	switch clean {
	case "f32", "f64":
		return "float", clean, true
	}

	// Preserve the established spelling tolerance for optional booleans.
	if strings.HasPrefix(clean, "Option<") && strings.HasSuffix(clean, ">") {
		inner := strings.TrimSpace(clean[len("Option<") : len(clean)-1])
		if inner == "bool" {
			return "*bool", clean, true
		}
	}

	// Unrecognized / complex type
	return "string", clean, false
}

// splitBalanced splits by delimiter ignoring commas inside <...> or (...)
func splitBalanced(s string, delim rune) []string {
	var result []string
	var current strings.Builder
	angleDepth := 0
	parenDepth := 0

	for _, ch := range s {
		switch ch {
		case '<':
			angleDepth++
			current.WriteRune(ch)
		case '>':
			if angleDepth > 0 {
				angleDepth--
			}
			current.WriteRune(ch)
		case '(':
			parenDepth++
			current.WriteRune(ch)
		case ')':
			if parenDepth > 0 {
				parenDepth--
			}
			current.WriteRune(ch)
		case delim:
			if angleDepth == 0 && parenDepth == 0 {
				result = append(result, strings.TrimSpace(current.String()))
				current.Reset()
			} else {
				current.WriteRune(ch)
			}
		default:
			current.WriteRune(ch)
		}
	}

	if current.Len() > 0 {
		result = append(result, strings.TrimSpace(current.String()))
	}
	return result
}

// removeComments strips // and /* */ comments while preserving strings
func removeComments(s string) string {
	var out strings.Builder
	inString := false
	inLineComment := false
	inBlockComment := false
	chars := []rune(s)
	n := len(chars)

	for i := 0; i < n; i++ {
		c := chars[i]

		if inLineComment {
			if c == '\n' {
				inLineComment = false
				out.WriteRune(c)
			}
			continue
		}

		if inBlockComment {
			if c == '*' && i+1 < n && chars[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		}

		if inString {
			if c == '\\' && i+1 < n {
				out.WriteRune(c)
				out.WriteRune(chars[i+1])
				i++
				continue
			}
			if c == '"' {
				inString = false
			}
			out.WriteRune(c)
			continue
		}

		// Not in string or comment
		if c == '"' {
			inString = true
			out.WriteRune(c)
			continue
		}

		if c == '/' && i+1 < n && chars[i+1] == '/' {
			inLineComment = true
			i++
			continue
		}

		if c == '/' && i+1 < n && chars[i+1] == '*' {
			inBlockComment = true
			i++
			continue
		}

		out.WriteRune(c)
	}

	return out.String()
}

// stripTestModules removes #[cfg(test)] and mod tests { ... } blocks
func stripTestModules(s string) string {
	re := regexp.MustCompile(`(?s)#\[cfg\(test\)\]\s*mod\s+[A-Za-z0-9_]+\s*\{`)
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}

	start := loc[1] - 1
	depth := 0
	end := -1
	chars := []rune(s)

	for i := start; i < len(chars); i++ {
		if chars[i] == '{' {
			depth++
		} else if chars[i] == '}' {
			depth--
			if depth == 0 {
				end = i
				break
			}
		}
	}

	if end != -1 {
		return s[:loc[0]] + s[end+1:]
	}
	return s[:loc[0]]
}

// stripImplBlocks removes impl ... { ... } blocks so only module-level functions are parsed
func stripImplBlocks(s string) string {
	re := regexp.MustCompile(`(?s)\bimpl(?:\s+<[^>]+>)?\s+[^{]+\{`)
	for {
		loc := re.FindStringIndex(s)
		if loc == nil {
			break
		}
		start := loc[1] - 1
		depth := 0
		end := -1
		chars := []rune(s)
		for i := start; i < len(chars); i++ {
			if chars[i] == '{' {
				depth++
			} else if chars[i] == '}' {
				depth--
				if depth == 0 {
					end = i
					break
				}
			}
		}
		if end != -1 {
			s = s[:loc[0]] + s[end+1:]
		} else {
			break
		}
	}
	return s
}

// copyExecutable copies file from src to dst and sets chmod 0755
func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return os.Chmod(dst, 0755)
}

// rustCommand prefers the invoking user's rustup-managed tools when setup was
// run through sudo, and supplies the matching HOME and PATH to that command.
func rustCommand(name string, args ...string) *exec.Cmd {
	home := os.Getenv("HOME")
	if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
		if usr, err := user.Lookup(sudoUser); err == nil {
			home = usr.HomeDir
		}
	} else if pkexecUID := os.Getenv("PKEXEC_UID"); pkexecUID != "" {
		if usr, err := user.LookupId(pkexecUID); err == nil {
			home = usr.HomeDir
		}
	}
	cargoBin := filepath.Join(home, ".cargo", "bin")
	executable := name
	if candidate := filepath.Join(cargoBin, name); home != "" {
		if _, err := os.Stat(candidate); err == nil {
			executable = candidate
		}
	}
	command := exec.Command(executable, args...)
	if home != "" {
		command.Env = replaceEnv(os.Environ(), "HOME", home)
		command.Env = replaceEnv(command.Env, "CARGO_HOME", filepath.Join(home, ".cargo"))
		command.Env = replaceEnv(command.Env, "RUSTUP_HOME", filepath.Join(home, ".rustup"))
		command.Env = replaceEnv(command.Env, "PATH", cargoBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return command
}

// buildRustCrossContainer retries a failed native Cargo cross-build inside a
// Debian Bookworm container matching the host CPU. Debian provides the target
// sysroot, keeping host-distribution paths out of the user's Cargo config.
func buildRustCrossContainer(projectDir, bridgePath string, crateDirs []string, target string, extraPackages []string, logLevel logger.LogLevel) error {
	engine := "docker"
	if _, err := exec.LookPath(engine); err != nil {
		if _, err := exec.LookPath("podman"); err != nil {
			return fmt.Errorf("neither docker nor podman is available")
		}
		engine = "podman"
	}

	hostArch := runtime.GOARCH
	platform := "linux/" + hostArch
	var dockerfile string
	switch {
	case hostArch == "amd64" && strings.HasPrefix(target, "aarch64-"):
		dockerfile = rustArm64CrossDockerfile
	case hostArch == "arm64" && strings.HasPrefix(target, "x86_64-"):
		dockerfile = rustAMD64CrossDockerfile
	default:
		return fmt.Errorf("unsupported Rust cross-build host/target combination: %s -> %s", hostArch, target)
	}
	targetArch := "amd64"
	if strings.HasPrefix(target, "aarch64-") {
		targetArch = "arm64"
	}
	dockerfile, err := rustDockerfileWithPackages(dockerfile, targetArch, extraPackages)
	if err != nil {
		return err
	}
	// The content hash invalidates the builder when the project dependency list changes.
	tag := rustImageTag("guify-rust-bookworm-v4-"+hostArch+"-"+strings.ReplaceAll(target, "-", "_"), dockerfile)
	if err := ensureRustCrossBuilderImage(engine, tag, platform, dockerfile, logLevel); err != nil {
		return err
	}

	projectDir, err = filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	uid, gid := os.Getuid(), os.Getgid()
	triple := strings.ToUpper(strings.ReplaceAll(target, "-", "_"))
	linker := linuxCrossLinker(map[bool]string{true: "arm64", false: "amd64"}[strings.HasPrefix(target, "aarch64-")])
	pkgConfigTriplet := "x86_64-linux-gnu"
	if strings.HasPrefix(target, "aarch64-") {
		pkgConfigTriplet = "aarch64-linux-gnu"
	}
	pkgConfigDirs := "/usr/lib/" + pkgConfigTriplet + "/pkgconfig:/usr/share/pkgconfig"
	baseArgs := []string{"run", "--rm", "--platform", platform, "--user", fmt.Sprintf("%d:%d", uid, gid)}
	if engine == "podman" {
		baseArgs = append(baseArgs, "--userns=keep-id")
	}
	baseArgs = append(baseArgs, "-v", projectDir+":/workspace:Z", "-w", "/workspace",
		"-e", "CARGO_HOME=/workspace/target/guify-cargo-home",
		"-e", "CARGO_TARGET_DIR=/workspace/target",
		"-e", "CARGO_TARGET_"+triple+"_LINKER="+linker,
		"-e", "PKG_CONFIG_ALLOW_CROSS=1",
		"-e", "PKG_CONFIG_SYSROOT_DIR=/",
		"-e", "PKG_CONFIG_PATH="+pkgConfigDirs,
		"-e", "PKG_CONFIG_LIBDIR="+pkgConfigDirs,
		"-e", "CARGO_TARGET_"+triple+"_RUSTFLAGS=", tag)
	if err := runRustContainer(engine, baseArgs, "cargo", "build", "--release", "--target", target); err != nil {
		return fmt.Errorf("container Cargo build failed: %w", err)
	}

	if bridgePath == "" {
		pruneRustCrossBuilderImages(engine, tag, logLevel)
		return nil
	}
	bridgeDir, err := os.MkdirTemp("", "guify-rust-bridge-")
	if err != nil {
		return fmt.Errorf("create temporary cdylib package: %w", err)
	}
	defer os.RemoveAll(bridgeDir)

	srcDir := filepath.Join(bridgeDir, "src")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		return err
	}
	if err := copyDirectoryFiles(filepath.Dir(bridgePath), srcDir); err != nil {
		return fmt.Errorf("copy bridge sources: %w", err)
	}
	bridgeSource, err := os.ReadFile(bridgePath)
	if err != nil {
		return fmt.Errorf("read bridge source: %w", err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "lib.rs"), bridgeSource, 0644); err != nil {
		return fmt.Errorf("write temporary cdylib source: %w", err)
	}

	var manifest strings.Builder
	manifest.WriteString("[package]\nname = \"guify_cross_bridge\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\ncrate-type = [\"cdylib\"]\n\n[dependencies]\n")
	projectDir, err = filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	for _, crateDir := range crateDirs {
		crateDir, err = filepath.Abs(crateDir)
		if err != nil {
			return fmt.Errorf("resolve crate directory: %w", err)
		}
		if filepath.Clean(crateDir) == filepath.Clean(projectDir) {
			continue // a package cannot depend on itself
		}
		crateName := getCrateName(crateDir)
		if crateName == "" {
			crateName = strings.ReplaceAll(filepath.Base(crateDir), "-", "_")
		}
		containerCratePath, pathErr := filepath.Rel(projectDir, crateDir)
		if pathErr != nil || containerCratePath == ".." || strings.HasPrefix(containerCratePath, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("Rust dependency crate %q is outside the project directory", crateDir)
		}
		containerCratePath = "/workspace/" + filepath.ToSlash(containerCratePath)
		manifest.WriteString(fmt.Sprintf("%s = { package = %s, path = %s }\n",
			strconv.Quote(strings.ReplaceAll(crateName, "-", "_")),
			strconv.Quote(crateName), strconv.Quote(containerCratePath)))
	}
	manifestPath := filepath.Join(bridgeDir, "Cargo.toml")
	if err := os.WriteFile(manifestPath, []byte(manifest.String()), 0644); err != nil {
		return fmt.Errorf("write temporary Cargo manifest: %w", err)
	}
	bridgeArgs := append([]string(nil), baseArgs[:len(baseArgs)-1]...)
	bridgeArgs = append(bridgeArgs, "-v", bridgeDir+":/bridge:Z", tag)
	if err := runRustContainer(engine, bridgeArgs, "cargo", "build", "--release", "--lib", "--target", target, "--manifest-path", "/bridge/Cargo.toml"); err != nil {
		return err
	}
	pruneRustCrossBuilderImages(engine, tag, logLevel)
	return nil
}

const rustArm64CrossDockerfile = `FROM debian:bookworm-slim
ENV DEBIAN_FRONTEND=noninteractive
RUN dpkg --add-architecture arm64 && apt-get update && apt-get install -y --no-install-recommends build-essential ca-certificates curl crossbuild-essential-arm64 pkg-config && rm -rf /var/lib/apt/lists/*
ENV CARGO_HOME=/usr/local/cargo RUSTUP_HOME=/usr/local/rustup PATH=/usr/local/cargo/bin:$PATH
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal --default-toolchain stable && rustup target add aarch64-unknown-linux-gnu
`

const rustAMD64CrossDockerfile = `FROM debian:bookworm-slim
ENV DEBIAN_FRONTEND=noninteractive
RUN dpkg --add-architecture amd64 && apt-get update && apt-get install -y --no-install-recommends build-essential ca-certificates curl crossbuild-essential-amd64 pkg-config && rm -rf /var/lib/apt/lists/*
ENV CARGO_HOME=/usr/local/cargo RUSTUP_HOME=/usr/local/rustup PATH=/usr/local/cargo/bin:$PATH
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal --default-toolchain stable && rustup target add x86_64-unknown-linux-gnu
`

const androidRustARM64Dockerfile = `FROM debian:bookworm-slim
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends build-essential ca-certificates clang curl lld llvm unzip && rm -rf /var/lib/apt/lists/*
ENV ANDROID_NDK_HOME=/opt/android-ndk
RUN curl -fsSL https://dl.google.com/android/repository/android-ndk-r26b-linux.zip -o /tmp/android-ndk.zip && unzip -q /tmp/android-ndk.zip -d /opt && mv /opt/android-ndk-r26b /opt/android-ndk && rm /tmp/android-ndk.zip
RUN printf '%s\n' '#!/bin/sh' 'NDK_LLVM=/opt/android-ndk/toolchains/llvm/prebuilt/linux-x86_64' 'exec clang --target=aarch64-linux-android26 --sysroot="$NDK_LLVM/sysroot" -resource-dir="$NDK_LLVM/lib/clang/17" --rtlib=compiler-rt -L"$NDK_LLVM/lib/clang/17/lib/linux/aarch64" -fuse-ld=lld "$@"' > /usr/local/bin/aarch64-linux-android-clang && chmod 0755 /usr/local/bin/aarch64-linux-android-clang
RUN printf '%s\n' '#!/bin/sh' 'NDK_LLVM=/opt/android-ndk/toolchains/llvm/prebuilt/linux-x86_64' 'exec clang++ --target=aarch64-linux-android26 --sysroot="$NDK_LLVM/sysroot" -resource-dir="$NDK_LLVM/lib/clang/17" --rtlib=compiler-rt -L"$NDK_LLVM/lib/clang/17/lib/linux/aarch64" -fuse-ld=lld "$@"' > /usr/local/bin/aarch64-linux-android-clang++ && chmod 0755 /usr/local/bin/aarch64-linux-android-clang++
RUN printf '%s\n' '#!/bin/sh' 'exec /usr/local/bin/aarch64-linux-android-clang "$@" -lc++abi' > /usr/local/bin/aarch64-linux-android-rust-linker && chmod 0755 /usr/local/bin/aarch64-linux-android-rust-linker
RUN printf 'int main(void) { return 0; }\n' | /usr/local/bin/aarch64-linux-android-clang -x c - -lunwind -o /tmp/android-link-check && rm /tmp/android-link-check
ENV RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo PATH=/usr/local/cargo/bin:$PATH
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal --default-toolchain stable --target aarch64-linux-android
`

// buildAndroidRustContainer runs the Android build in a native ARM64 container.
// A host-architecture Clang driver links against Google's Android NDK sysroot.
func buildAndroidRustContainer(projectDir, crateName, binaryName string, extraPackages []string, logLevel logger.LogLevel) error {
	engine := "docker"
	if _, err := exec.LookPath(engine); err != nil {
		if _, err := exec.LookPath("podman"); err != nil {
			return fmt.Errorf("neither docker nor podman is available")
		}
		engine = "podman"
	}
	dockerfile, err := rustAndroidDockerfileWithPackages(extraPackages)
	if err != nil {
		return err
	}
	tag := rustImageTag("guify-rust-android-arm64-v6", dockerfile)
	if err := ensureRustCrossBuilderImage(engine, tag, "linux/arm64", dockerfile, logLevel); err != nil {
		return err
	}
	projectDir, err = filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	cacheDir := filepath.Join(projectDir, "target", "guify-android-container")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return fmt.Errorf("create Android container cache directory: %w", err)
	}
	uid, gid := os.Getuid(), os.Getgid()
	ndkHome := "/opt/android-ndk"
	linker := "/usr/local/bin/aarch64-linux-android-clang"
	args := []string{"run", "--rm", "--platform", "linux/arm64", "--user", fmt.Sprintf("%d:%d", uid, gid)}
	if engine == "podman" {
		args = append(args, "--userns=keep-id")
	}
	args = append(args, "-v", projectDir+":/workspace:Z", "-w", "/workspace",
		"-e", "HOME=/workspace/target/guify-android-container/home",
		"-e", "CARGO_HOME=/workspace/target/guify-android-container/cargo-home",
		"-e", "CARGO_TARGET_DIR=/workspace/target",
		"-e", "ANDROID_NDK_HOME="+ndkHome,
		"-e", "CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER=/usr/local/bin/aarch64-linux-android-rust-linker",
		"-e", "CC_aarch64_linux_android="+linker,
		"-e", "CC_aarch64-linux-android="+linker,
		"-e", "CXX_aarch64_linux_android=/usr/local/bin/aarch64-linux-android-clang++",
		"-e", "CXX_aarch64-linux-android=/usr/local/bin/aarch64-linux-android-clang++",
		"-e", "AR_aarch64_linux_android=/usr/bin/llvm-ar", tag)
	if err := runRustContainer(engine, args, "cargo", "build", "--release", "--target", "aarch64-linux-android"); err != nil {
		return fmt.Errorf("container Cargo build failed: %w", err)
	}

	artifact := filepath.Join(projectDir, "target", "aarch64-linux-android", "release", crateName)
	destination := binaryName + "_android_aarch64"
	if err := copyExecutable(artifact, destination); err != nil {
		if hasBinaryTarget(projectDir) {
			return fmt.Errorf("copy Android executable: %w", err)
		}
		return nil
	}
	logger.Info(logLevel, "  • Built Android AArch64 executable in ARM64 Debian container: %s", destination)
	pruneAndroidRustBuilderImages(engine, tag, logLevel)
	return nil
}

func rustImageTag(prefix, dockerfile string) string {
	digest := sha256.Sum256([]byte(dockerfile))
	return prefix + "-" + fmt.Sprintf("%x", digest[:6])
}

var validDebianPackageSpec = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(?::[a-z0-9]+)?(?:=[a-zA-Z0-9.+:~_-]+)?$`)

func rustDockerfileWithPackages(base, targetArch string, extra []string) (string, error) {
	packages := make([]string, 0, len(extra))
	for _, raw := range extra {
		pkg := strings.TrimSpace(raw)
		if pkg == "" {
			continue
		}
		if !validDebianPackageSpec.MatchString(pkg) {
			return "", fmt.Errorf("invalid Debian package spec %q", pkg)
		}
		name, version, hasVersion := strings.Cut(pkg, "=")
		if !strings.Contains(name, ":") {
			name += ":" + targetArch
		}
		if hasVersion {
			name += "=" + version
		}
		packages = append(packages, name)
	}
	if len(packages) == 0 {
		return base, nil
	}
	marker := "pkg-config"
	return strings.Replace(base, marker, strings.Join(packages, " ")+" "+marker, 1), nil
}

func rustAndroidDockerfileWithPackages(extra []string) (string, error) {
	packages := make([]string, 0, len(extra))
	for _, pkg := range extra {
		pkg = strings.TrimSpace(pkg)
		if pkg == "" {
			continue
		}
		if !validDebianPackageSpec.MatchString(pkg) {
			return "", fmt.Errorf("invalid Debian package spec %q", pkg)
		}
		packages = append(packages, pkg)
	}
	if len(packages) == 0 {
		return androidRustARM64Dockerfile, nil
	}
	marker := "llvm unzip &&"
	return strings.Replace(androidRustARM64Dockerfile, marker, "llvm unzip "+strings.Join(packages, " ")+" &&", 1), nil
}

func ensureRustCrossBuilderImage(engine, tag, platform, dockerfile string, logLevel logger.LogLevel) error {
	inspect := exec.Command(engine, "image", "inspect", "--format={{.Os}}/{{.Architecture}}", tag)
	if output, err := inspect.Output(); err == nil && strings.TrimSpace(string(output)) == platform {
		return nil
	}
	logger.Info(logLevel, "Building Debian Rust cross-builder image %s for %s", tag, platform)
	build := exec.Command(engine, "build", "--platform", platform, "-t", tag, "-")
	build.Stdin = strings.NewReader(dockerfile)
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build Rust cross-builder image %q: %w", tag, err)
	}
	return nil
}

// pruneAndroidRustBuilderImages removes superseded Android builder image tags
// after the current ARM64 image is available. Other images are left untouched.
func pruneAndroidRustBuilderImages(engine, currentTag string, logLevel logger.LogLevel) {
	cmd := exec.Command(engine, "images", "--format={{.Repository}}:{{.Tag}}")
	output, err := cmd.Output()
	if err != nil {
		logger.Warn(logLevel, "Could not list cached Android Rust builder images for cleanup: %v", err)
		return
	}
	for _, image := range strings.Split(string(output), "\n") {
		image = strings.TrimSpace(image)
		if image == "" || image == currentTag {
			continue
		}
		repo, _, found := strings.Cut(image, ":")
		if !found || (!strings.HasPrefix(repo, "guify-rust-android-arm64") && !strings.Contains(repo, "/guify-rust-android-arm64")) {
			continue
		}
		if err := exec.Command(engine, "image", "rm", "-f", image).Run(); err != nil {
			logger.Warn(logLevel, "Could not remove stale Android Rust builder image %s: %v", image, err)
			continue
		}
		logger.Info(logLevel, "Removed stale Android Rust builder image %s", image)
	}
}

// pruneRustCrossBuilderImages removes older images owned by this Rust builder.
// It runs only after the current image is available and leaves unrelated images
// and the current builder untouched.
func pruneRustCrossBuilderImages(engine, currentTag string, logLevel logger.LogLevel) {
	cmd := exec.Command(engine, "images", "--format={{.Repository}}:{{.Tag}}")
	output, err := cmd.Output()
	if err != nil {
		logger.Warn(logLevel, "Could not list cached Rust builder images for cleanup: %v", err)
		return
	}

	for _, image := range strings.Split(string(output), "\n") {
		repo, _, found := strings.Cut(strings.TrimSpace(image), ":")
		if !found || (!strings.HasPrefix(repo, "guify-rust-bookworm-") && !strings.Contains(repo, "/guify-rust-bookworm-")) {
			continue
		}
		if repo == currentTag || strings.HasSuffix(repo, "/"+currentTag) {
			continue
		}
		if err := exec.Command(engine, "image", "rm", "-f", image).Run(); err != nil {
			logger.Warn(logLevel, "Could not remove stale Rust builder image %s: %v", image, err)
			continue
		}
		logger.Info(logLevel, "Removed stale Rust builder image %s", image)
	}
}

func runRustContainer(engine string, args []string, command ...string) error {
	args = append(append([]string(nil), args...), command...)
	cmd := exec.Command(engine, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", engine, strings.Join(args, " "), err)
	}
	return nil
}

// buildRustBridgeLibrary builds the generated bridge through Cargo so Cargo
// resolves path dependencies and selects compatible artifacts for each target.
func buildRustBridgeLibrary(projectDir, bridgePath string, crateDirs []string, target, linker, destination string) error {
	projectDir, err := filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve Rust project directory: %w", err)
	}
	bridgePath, err = filepath.Abs(bridgePath)
	if err != nil {
		return fmt.Errorf("resolve generated bridge path: %w", err)
	}
	bridgeDir := filepath.Join(projectDir, "target", "guify-rust-bridge")
	srcDir := filepath.Join(bridgeDir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return fmt.Errorf("create Cargo bridge source directory: %w", err)
	}
	if err := copyDirectoryFiles(filepath.Dir(bridgePath), srcDir); err != nil {
		return fmt.Errorf("copy bridge source files: %w", err)
	}
	bridgeSource, err := os.ReadFile(bridgePath)
	if err != nil {
		return fmt.Errorf("read generated bridge: %w", err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "lib.rs"), bridgeSource, 0o644); err != nil {
		return fmt.Errorf("write Cargo bridge lib.rs: %w", err)
	}

	var manifest strings.Builder
	manifest.WriteString("[workspace]\n\n[package]\nname = \"guify_rust_bridge\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\ncrate-type = [\"cdylib\"]\n\n[dependencies]\n")
	for _, crateDir := range crateDirs {
		crateDir, err = filepath.Abs(crateDir)
		if err != nil {
			return fmt.Errorf("resolve Rust dependency directory: %w", err)
		}
		crateName := getCrateName(crateDir)
		if crateName == "" {
			crateName = strings.ReplaceAll(filepath.Base(crateDir), "-", "_")
		}
		manifest.WriteString(fmt.Sprintf("%s = { package = %s, path = %s }\n",
			strconv.Quote(strings.ReplaceAll(crateName, "-", "_")),
			strconv.Quote(crateName),
			strconv.Quote(crateDir)))
	}
	manifestPath := filepath.Join(bridgeDir, "Cargo.toml")
	if err := os.WriteFile(manifestPath, []byte(manifest.String()), 0o644); err != nil {
		return fmt.Errorf("write Cargo bridge manifest: %w", err)
	}

	cargoArgs := []string{"build", "--release", "--lib", "--manifest-path", manifestPath}
	if target != "" {
		cargoArgs = append(cargoArgs, "--target", target)
	}
	cmd := rustCommand("cargo", cargoArgs...)
	cmd.Dir = bridgeDir
	cmd.Env = replaceEnv(cmd.Env, "CARGO_TARGET_DIR", filepath.Join(projectDir, "target"))
	if target != "" && linker != "" {
		targetKey := "CARGO_TARGET_" + strings.ToUpper(strings.ReplaceAll(target, "-", "_")) + "_LINKER"
		cmd.Env = replaceEnv(cmd.Env, targetKey, linker)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout = io.MultiWriter(os.Stdout, &stdout)
	cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Cargo bridge build failed for target %q: %w\nmanifest: %s\nstdout:\n%s\nstderr:\n%s", target, err, manifestPath, stdout.String(), stderr.String())
	}

	releaseDir := filepath.Join(projectDir, "target", "release")
	if target != "" {
		releaseDir = filepath.Join(projectDir, "target", target, "release")
	}
	artifact := filepath.Join(releaseDir, "libguify_rust_bridge.so")
	if err := copyExecutable(artifact, destination); err != nil {
		return fmt.Errorf("copy Cargo-built bridge library %s to %s: %w", artifact, destination, err)
	}
	return nil
}

func copyDirectoryFiles(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path == source {
				return nil
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			return os.MkdirAll(filepath.Join(destination, rel), 0755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(destination, rel)
		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}
		return os.WriteFile(targetPath, data, info.Mode().Perm())
	})
}

func replaceEnv(env []string, key, value string) []string {
	prefix := key + "="
	updated := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			updated = append(updated, entry)
		}
	}
	return append(updated, prefix+value)
}

func linuxArchSuffix(goarch string) string {
	if goarch == "arm64" || goarch == "aarch64" {
		return "linux_aarch64"
	}
	return "linux_amd64"
}

func linuxRustTarget(goarch string) string {
	if goarch == "arm64" || goarch == "aarch64" {
		return "aarch64-unknown-linux-gnu"
	}
	return "x86_64-unknown-linux-gnu"
}

func linuxCrossLinker(goarch string) string {
	if goarch == "arm64" || goarch == "aarch64" {
		return "aarch64-linux-gnu-gcc"
	}
	return "x86_64-linux-gnu-gcc"
}

// toPascalCase converts snake_case or camelCase to PascalCase
func toPascalCase(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	})
	var out []string
	for _, part := range parts {
		words := internal_utils.SplitCamelCase(part)
		for _, w := range words {
			if len(w) > 0 {
				out = append(out, strings.ToUpper(w[:1])+strings.ToLower(w[1:]))
			}
		}
	}
	return strings.Join(out, "")
}
