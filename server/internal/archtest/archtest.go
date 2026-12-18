package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const module = "github.com/mmcdole/kivo"

// fault is the package of errors, in the lowest layer, so every package
// may import it.
const fault = "fault"

// ffmpeg is the package that runs ffmpeg and ffprobe. Only cmd/kivo may
// import it. Components call it through interfaces of their own.
const ffmpeg = "media/ffmpeg"

// egress is the only package that sends a request or dials. Any other
// package that calls out does so through its client.
const egress = "egress"

// store is the only package that begins, commits or rolls back a
// transaction. Every other package writes in the *store.Tx that
// store.Write hands it, and reads in store.Read's *sql.Tx.
const store = "store"

// layer is one of the architecture's layers, with its components.
type layer struct {
	Name       string
	Components []string
}

// layers are the server's architectural layers, lowest first, matching the
// diagram in ARCHITECTURE.md. A component may import any component in its own
// layer or a lower one, never one in a higher layer, and imports stay acyclic
// across components. cmd/kivo sits above them all and wires the server
// together. A component may always import its own subpackages. Every package
// under internal except archtest belongs to exactly one layer.
var layers = []layer{
	// Leaves: shared primitives, pure parsers, media types, version, and outbound HTTP.
	// No database, no settings, no domain services.
	{"leaves", []string{
		"fault", "id", "events", "disk", "keylock", "atomicfile", "cachedir", "egress",
		"media", "parse", "version", "delivery",
	}},

	// Runtime: SQLite access, typed settings, background task runner, admin activity log, and LAN discovery.
	{"runtime", []string{
		"store", "config", "tasks", "activity", "discovery",
	}},

	// Accounts: users, library grants, preferences, credentials, and sessions.
	// Kept below the media catalog and watch state so auth never depends on them.
	{"accounts", []string{
		"users", "auth",
	}},

	// Domain: the media catalog, per-user watch state/lists, and read-only UI projections.
	{"domain", []string{
		"catalog", "workquery", "userstate", "query",
	}},

	// Pipeline: filesystem scanning, metadata/artwork fetching, identification, and media prep.
	{"pipeline", []string{
		"scan", "metadata", "identify", "previews", "markers", "subtitles",
	}},

	// Media planning and job execution shared by plays and downloads.
	{"transcoding", []string{"transcode"}},
	{"planning", []string{"mediaplan"}},
	{"serving", []string{"playback", "downloads"}},

	// API: HTTP and WebSocket transport, authentication/access checks, and wire conversion.
	{"api", []string{
		"api",
	}},
}

// outbound are the names in net/http and net that send a request or dial.
// Only egress uses them.
var outbound = map[string][]string{
	"net/http": {"Client", "Transport", "DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm", "NewRequest", "NewRequestWithContext"},
	"net":      {"Dial", "DialTimeout", "Dialer", "DialIP", "DialTCP", "DialUDP", "DialUnix"},
}

// pure lists the packages that decide only from what they're given, with
// the internal packages each may import. They reach no database, ffmpeg or
// files, so they import none of impure either.
var pure = map[string][]string{
	"markers/detect": {"id", "media"},
	"delivery":       {"id", "media"},
	"workquery":      {"catalog", "id", "store"},
	"parse":          {},
}

// impure are the standard packages that reach outside the program.
var impure = []string{"database/sql", "io/fs", "net", "os", "os/exec", "syscall"}

// owns lists what each component may write, following the architecture's
// component table. An entry is a whole table, or a column of another
// component's table, such as "work.refreshed_at", which only its owners
// update. query owns nothing and may only read. Its statements are in its
// Go code, so its own TestReadOnly checks them.
var owns = map[string][]string{
	"tasks":    {"task"},
	"activity": {"activity"},
	"config":   {"setting"},
	"users":    {"user", "library_grant", "user_library"},
	"auth":     {"credential", "session", "api_key", "cast_token", "invite", "invite_library"},
	// catalog clears media_file.identified when a file's version changes
	// under it, and identify sets it.
	"catalog": {"library", "library_folder", "media_file", "media_track", "media_chapter", "media_attachment", "work", "work_library",
		"work_external_id", "media_version", "media_version_work", "person", "person_external_id", "credit", "genre", "work_genre",
		"tag", "work_tag", "company", "work_company", "collection", "collection_work", "collection_fts", "work_fts", "person_fts",
		"book", "book_series", "book_series_book", "trailer", "work_recommendation", "media_file.identified"},
	"metadata":  {"provider_cache", "image", "work.refreshed_at", "work.refresh_error"},
	"userstate": {"user_state", "play_event", "track_choice", "list", "list_work", "user_home_row"},
	"scan": {"scan_dir", "scan_folder", "media_file.probed", "media_file.probe_error",
		"library_folder.reachable", "library_folder.last_scan_at"},
	"identify":  {"match", "work_folder", "media_file.identified"},
	"markers":   {"media_marker", "marker_file"},
	"previews":  {"preview_file"},
	"subtitles": {"subtitle_file"},
	"downloads": {"download"},
}

// violation is one broken rule, printed as "file: message".
type violation struct {
	File, Msg string
}

func (v violation) String() string { return v.File + ": " + v.Msg }

// checkLayers reports components placed in more than one layer.
func checkLayers(layers []layer) []violation {
	var out []violation
	seen := map[string]string{}
	for _, l := range layers {
		for _, c := range l.Components {
			if was, ok := seen[c]; ok {
				out = append(out, violation{"layers", fmt.Sprintf("%s is in both %s and %s", c, was, l.Name)})
			}
			seen[c] = l.Name
		}
	}
	return out
}

// layerOf returns the index of the layer c is in.
func layerOf(layers []layer, c string) (int, bool) {
	for i, l := range layers {
		if slices.Contains(l.Components, c) {
			return i, true
		}
	}
	return 0, false
}

// checkCycles reports cycles among components, based on how their files
// import each other. The compiler forbids cycles among packages, but not
// among components, whose subpackages could close a cycle.
func checkCycles(files []goFile) []violation {
	imports := map[string][]string{}
	for _, f := range files {
		from := component(f.Path)
		for _, imp := range f.Imports {
			if rest, ok := internal(imp); ok && component(rest) != from && !slices.Contains(imports[from], component(rest)) {
				imports[from] = append(imports[from], component(rest))
			}
		}
	}
	var out []violation
	const (
		unvisited = iota
		visiting
		done
	)
	state := map[string]int{}
	var path []string
	var visit func(string)
	visit = func(c string) {
		switch state[c] {
		case visiting:
			i := slices.Index(path, c)
			out = append(out, violation{"imports", "cycle: " + strings.Join(append(path[i:], c), " → ")})
			return
		case done:
			return
		}
		state[c] = visiting
		path = append(path, c)
		for _, d := range slices.Sorted(slices.Values(imports[c])) {
			visit(d)
		}
		path = path[:len(path)-1]
		state[c] = done
	}
	for _, c := range slices.Sorted(maps.Keys(imports)) {
		visit(c)
	}
	return out
}

// goFile is one non-test Go file under the internal directory. It holds the
// file's path and package directory, relative to the internal directory,
// its import paths, and the lines that call time.Now.
type goFile struct {
	Path, Pkg string
	Imports   []string
	Now       []int
}

// readFiles parses every non-test Go file under internalDir. Test files
// may import anything, since they use other packages' test helpers.
func readFiles(internalDir string) ([]goFile, error) {
	var out []goFile
	err := walkGo(internalDir, 0, func(rel string, fset *token.FileSet, f *ast.File) {
		gf := goFile{Path: rel, Pkg: path.Dir(rel)}
		clock := ""
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			gf.Imports = append(gf.Imports, p)
			if p == "time" {
				clock = "time"
				if imp.Name != nil {
					clock = imp.Name.Name
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Now" {
				if x, ok := sel.X.(*ast.Ident); ok && clock != "" && x.Name == clock {
					gf.Now = append(gf.Now, fset.Position(sel.Pos()).Line)
				}
			}
			return true
		})
		out = append(out, gf)
	})
	return out, err
}

// walkGo parses every non-test Go file under internalDir with mode, and
// calls fn with its path relative to internalDir.
func walkGo(internalDir string, mode parser.Mode, fn func(rel string, fset *token.FileSet, f *ast.File)) error {
	fset := token.NewFileSet()
	return filepath.WalkDir(internalDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, mode)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(internalDir, p)
		fn(filepath.ToSlash(rel), fset, f)
		return nil
	})
}

// eachFile parses every non-test, hand-written Go file under internalDir.
func eachFile(internalDir string, fn func(rel string, fset *token.FileSet, f *ast.File)) error {
	return walkGo(internalDir, parser.ParseComments, func(rel string, fset *token.FileSet, f *ast.File) {
		if !ast.IsGenerated(f) {
			fn(rel, fset, f)
		}
	})
}

// internal returns an import path's path under internal/, if it has one.
func internal(imp string) (string, bool) {
	return strings.CutPrefix(imp, module+"/internal/")
}

// checkImports reports imports of a component in a higher layer than the
// importer's, imports of media/ffmpeg from outside it, and components in
// no layer.
func checkImports(files []goFile, layers []layer) []violation {
	var out []violation
	unplaced := map[string]bool{}
	for _, f := range files {
		from := component(f.Path)
		if from == "archtest" {
			continue
		}
		at, placed := layerOf(layers, from)
		if !placed {
			if !unplaced[from] {
				out = append(out, violation{"layers", fmt.Sprintf("%s is in no layer", from)})
			}
			unplaced[from] = true
			continue
		}
		for _, imp := range f.Imports {
			if v, ok := checkImport(f.Path, imp, layers, at); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

// checkImport checks one import by a file of a component in layer at. It
// reports an import of media/ffmpeg from outside it, or of a component in a
// higher layer.
func checkImport(file, imp string, layers []layer, at int) (violation, bool) {
	rest, ok := internal(imp)
	if !ok {
		return violation{}, false
	}
	// Live plays and offline downloads have independent lifecycles.
	from, to := component(file), component(rest)
	if (from == "playback" && to == "downloads") || (from == "downloads" && to == "playback") {
		return violation{file, fmt.Sprintf("%s may not import %s", from, imp)}, true
	}
	if rest == ffmpeg && !strings.HasPrefix(file, ffmpeg+"/") {
		return violation{file, fmt.Sprintf("only cmd/kivo may import %s", imp)}, true
	}
	if above, ok := layerOf(layers, component(rest)); ok && above > at {
		return violation{file, fmt.Sprintf("%s, in %s, may not import %s, in %s", component(file), layers[at].Name, imp, layers[above].Name)}, true
	}
	return violation{}, false
}

// rootOnly are the components that must reach every other component
// through its root package. api only converts, and query only reads, so
// neither may reach another component's internals, such as catalog's
// generated statements.
var rootOnly = []string{"api", "query"}

// checkSubpackages reports files of a rootOnly component importing another
// component's subpackage.
func checkSubpackages(files []goFile) []violation {
	var out []violation
	for _, f := range files {
		from := component(f.Path)
		if !slices.Contains(rootOnly, from) {
			continue
		}
		for _, imp := range f.Imports {
			rest, ok := internal(imp)
			if !ok || component(rest) == from || rest == component(rest) {
				continue
			}
			out = append(out, violation{f.Path, fmt.Sprintf("%s may import only %s's root package, not %s", from, component(rest), imp)})
		}
	}
	return out
}

// checkPure reports files of a pure package that import an internal
// package outside its list, or an impure standard package or one under it,
// or that read the clock. It also reports pure packages with no files.
func checkPure(files []goFile, pure map[string][]string) []violation {
	var out []violation
	seen := map[string]bool{}
	for _, f := range files {
		allowed, ok := pure[f.Pkg]
		if !ok {
			continue
		}
		seen[f.Pkg] = true
		for _, imp := range f.Imports {
			rest, in := internal(imp)
			if in && !slices.Contains(allowed, rest) && rest != fault ||
				slices.ContainsFunc(impure, func(p string) bool { return imp == p || strings.HasPrefix(imp, p+"/") }) {
				out = append(out, violation{f.Path, fmt.Sprintf("pure package %s may not import %s", f.Pkg, imp)})
			}
		}
		for _, line := range f.Now {
			out = append(out, violation{f.Path, fmt.Sprintf("pure package %s may not call time.Now, at line %d", f.Pkg, line)})
		}
	}
	for _, p := range slices.Sorted(maps.Keys(pure)) {
		if !seen[p] {
			out = append(out, violation{"pure", fmt.Sprintf("%s has no files", p)})
		}
	}
	return out
}

// checkOutbound reports each use of a name in names in a non-test file
// outside egress. names is keyed by import path.
func checkOutbound(internalDir string, names map[string][]string) ([]violation, error) {
	var out []violation
	err := eachFile(internalDir, func(rel string, fset *token.FileSet, f *ast.File) {
		if path.Dir(rel) == egress {
			return
		}
		local := map[string]string{} // the import path of each package in names, by the file's name for it
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if _, ok := names[p]; !ok {
				continue
			}
			name := path.Base(p)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			local[name] = p
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if p, in := local[pkg.Name]; in && slices.Contains(names[p], sel.Sel.Name) {
				at := fmt.Sprintf("%s:%d", rel, fset.Position(sel.Pos()).Line)
				out = append(out, violation{at, fmt.Sprintf("%s.%s calls out: call out through %s", p, sel.Sel.Name, egress)})
			}
			return true
		})
	})
	return out, err
}

func component(rel string) string {
	c, _, _ := strings.Cut(rel, "/")
	return c
}

var (
	lineComment  = regexp.MustCompile(`--[^\n]*`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	writeTarget  = regexp.MustCompile(`(?i)\b(insert(?:\s+or\s+\w+)?\s+into|replace\s+into|update(?:\s+or\s+\w+)?|delete\s+from)\s+["\x60\[]?(\w+)["\x60\]]?`)
	columnList   = regexp.MustCompile(`^\s*\(([^)]*)\)`)
	setKw        = regexp.MustCompile(`(?i)\bset\b`)
	identifier   = regexp.MustCompile(`\w+`)
	statementKw  = regexp.MustCompile(`(?i)^\s*(\w+)`)
	readOnlyKw   = []string{"select", "with", "values", "explain"}
	forbiddenKw  = regexp.MustCompile(`(?i)\b(insert|update|delete|replace|create|drop|alter|pragma|attach|vacuum)\b`)
)

// checkWrites scans each component's queries/*.sql under internalDir. A
// component may write a table it owns, except the columns another
// component owns in it. It may update the columns it owns in another
// component's table, and nothing else there. A component that owns nothing
// may only read.
func checkWrites(internalDir string, owns map[string][]string) ([]violation, error) {
	columnOwners := map[string][]string{}
	for comp, owned := range owns {
		for _, o := range owned {
			if strings.Contains(o, ".") {
				columnOwners[o] = append(columnOwners[o], comp)
			}
		}
	}
	var out []violation
	files, err := filepath.Glob(filepath.Join(internalDir, "*", "queries", "*.sql"))
	if err != nil {
		return nil, err
	}
	for _, p := range files {
		rel, _ := filepath.Rel(internalDir, p)
		rel = filepath.ToSlash(rel)
		comp := component(rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		sql := blockComment.ReplaceAllString(lineComment.ReplaceAllString(string(b), ""), "")
		owned, ownsAny := owns[comp]
		for stmt := range strings.SplitSeq(sql, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if !ownsAny {
				kw := strings.ToLower(statementKw.FindStringSubmatch(stmt)[1])
				if !slices.Contains(readOnlyKw, kw) || forbiddenKw.MatchString(stmt) {
					out = append(out, violation{rel, fmt.Sprintf("%s owns no tables and may only read: %q", comp, firstLine(stmt))})
				}
				continue
			}
			for _, w := range writes(stmt) {
				if msg := checkWrite(comp, owned, columnOwners, w); msg != "" {
					out = append(out, violation{rel, msg})
				}
			}
		}
	}
	return out, nil
}

// tableWrite is a table that a statement writes, and the columns it names.
// A delete, or an insert that names no columns, has none.
type tableWrite struct {
	table   string
	update  bool
	columns []string
}

// checkWrite returns why comp may not make write w, or "" if it may.
func checkWrite(comp string, owned []string, columnOwners map[string][]string, w tableWrite) string {
	if slices.Contains(owned, w.table) {
		for _, c := range w.columns {
			if o, ok := columnOwners[w.table+"."+c]; ok && !slices.Contains(o, comp) {
				return fmt.Sprintf("%s may not write %s.%s, which %s owns", comp, w.table, c, strings.Join(o, " and "))
			}
		}
		return ""
	}
	if !w.update {
		return fmt.Sprintf("%s may not write table %s", comp, w.table)
	}
	for _, c := range w.columns {
		if !slices.Contains(owned, w.table+"."+c) {
			return fmt.Sprintf("%s may not write %s.%s", comp, w.table, c)
		}
	}
	return ""
}

// writes lists the writes of one statement. An upsert's DO UPDATE SET adds
// its columns to those of its insert.
func writes(stmt string) []tableWrite {
	var out []tableWrite
	for _, m := range writeTarget.FindAllStringSubmatchIndex(stmt, -1) {
		verb := strings.ToLower(stmt[m[2]:m[3]])
		table := strings.ToLower(stmt[m[4]:m[5]])
		rest := stmt[m[1]:]
		switch {
		case strings.HasPrefix(verb, "update") && table == "set": // ON CONFLICT … DO UPDATE SET
			if len(out) > 0 {
				out[len(out)-1].columns = append(out[len(out)-1].columns, setColumns(rest)...)
			}
		case strings.HasPrefix(verb, "update"):
			w := tableWrite{table: table, update: true}
			if loc := setKw.FindStringIndex(rest); loc != nil {
				w.columns = setColumns(rest[loc[1]:])
			}
			out = append(out, w)
		case strings.HasPrefix(verb, "delete"):
			out = append(out, tableWrite{table: table})
		default:
			w := tableWrite{table: table}
			if c := columnList.FindStringSubmatch(rest); c != nil {
				w.columns = identifier.FindAllString(strings.ToLower(c[1]), -1)
			}
			out = append(out, w)
		}
	}
	return out
}

// setColumns returns the columns a SET clause assigns. It reads s up to
// the clause's end, which is a WHERE, FROM or RETURNING outside
// parentheses.
func setColumns(s string) []string {
	var cols []string
	depth, start := 0, 0
	assign := func(end int) {
		lhs, _, _ := strings.Cut(s[start:end], "=")
		cols = append(cols, identifier.FindAllString(strings.ToLower(lhs), -1)...)
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				assign(i)
				start = i + 1
			}
		}
		if depth == 0 && (i == 0 || !isWord(s[i-1])) && clauseEnd(s[i:]) {
			assign(i)
			return cols
		}
	}
	assign(len(s))
	return cols
}

// clauseEnd reports whether s starts with a keyword that ends a SET clause.
func clauseEnd(s string) bool {
	for _, kw := range []string{"where", "from", "returning"} {
		if len(s) >= len(kw) && strings.EqualFold(s[:len(kw)], kw) && (len(s) == len(kw) || !isWord(s[len(kw)])) {
			return true
		}
	}
	return false
}

func isWord(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// txControl are the database/sql methods that begin, commit or roll back a
// transaction.
var txControl = []string{"Begin", "BeginTx", "Commit", "Rollback"}

// checkTransactions reports each use of a method named in txControl in a
// non-test file outside store.
func checkTransactions(internalDir string) ([]violation, error) {
	var out []violation
	err := eachFile(internalDir, func(rel string, fset *token.FileSet, f *ast.File) {
		if component(rel) == store {
			return
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if ok && slices.Contains(txControl, sel.Sel.Name) {
				at := fmt.Sprintf("%s:%d", rel, fset.Position(sel.Pos()).Line)
				out = append(out, violation{at, fmt.Sprintf("%s controls a transaction: write through store.Write and read through store.Read", sel.Sel.Name)})
			}
			return true
		})
	})
	return out, err
}

// checkNoTesting reports non-test files outside test-helper packages (whose
// base package directory ends in "test", such as storetest or catalogtest)
// that import "testing" or any subpackage of it.
func checkNoTesting(files []goFile) []violation {
	var out []violation
	for _, f := range files {
		if strings.HasSuffix(path.Base(f.Pkg), "test") {
			continue
		}
		for _, imp := range f.Imports {
			if imp == "testing" || strings.HasPrefix(imp, "testing/") {
				out = append(out, violation{f.Path, fmt.Sprintf("production file may not import %s", imp)})
			}
		}
	}
	return out
}
