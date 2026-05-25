//go:build !codekg_no_python

package treesitter

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/python"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

// PythonParser implements parser.LanguageParser for Python sources.
//
// Qualified names: <module-path>.<Class>[.<method>]
// Module path is the dotted directory chain from the nearest __init__.py
// ancestor (or the repo root) plus the file's stem.
//
// Relations: CONTAINS, IMPORTS, EXTENDS
type PythonParser struct{}

func NewPythonParser() *PythonParser     { return &PythonParser{} }
func (p *PythonParser) Language() string { return "python" }
func (p *PythonParser) Extensions() []string {
	return []string{".py"}
}
func (p *PythonParser) Relations() []model.RelationType {
	return []model.RelationType{model.RelationContains, model.RelationImports, model.RelationExtends}
}

func pythonParsers() []parser.LanguageParser { return []parser.LanguageParser{NewPythonParser()} }

func (p *PythonParser) ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts parser.ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	ts := sitter.NewParser()
	ts.SetLanguage(python.GetLanguage())
	tree, err := ts.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, nil, fmt.Errorf("python parse: %w", err)
	}
	defer tree.Close()
	root := tree.RootNode()

	module := pythonModulePath(relPath)
	fileQName := module
	fileID := EntityID(repoID, relPath, string(model.EntityTypeFile), fileQName, "")
	fileEntity := model.CodeEntity{
		ID:        fileID,
		RepoID:    repoID,
		Type:      model.EntityTypeFile,
		Name:      filepath.Base(relPath),
		FilePath:  filepath.ToSlash(relPath),
		Language:  "python",
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Metadata:  map[string]string{"module": module, "qualified_name": fileQName},
	}
	entities := []model.CodeEntity{fileEntity}
	var relations []model.CodeRelation

	for _, imp := range pythonImports(root, src) {
		pkgID := EntityID(repoID, "@imports/"+imp, string(model.EntityTypePackage), imp, "")
		entities = append(entities, model.CodeEntity{
			ID: pkgID, RepoID: repoID, Type: model.EntityTypePackage,
			Name: imp, FilePath: "@imports/" + imp, Language: "python",
			StartLine: 1, EndLine: 1,
			Metadata: map[string]string{"qualified_name": imp, "synthetic": "true"},
		})
		relations = append(relations, model.CodeRelation{
			SourceID: fileID, TargetID: pkgID, Type: model.RelationImports, Weight: 1.0, Context: imp,
		})
	}

	pythonWalk(root, src, repoID, relPath, module, fileID, opts, &entities, &relations)
	return entities, relations, nil
}

func pythonWalk(node *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		switch c.Type() {
		case "decorated_definition":
			// Recurse into the decorated child (function/class).
			if def := c.ChildByFieldName("definition"); def != nil {
				pythonProcessDef(def, src, repoID, relPath, owner, ownerID, opts, entities, relations, pythonDecorators(c, src))
			}
		case "function_definition", "class_definition":
			pythonProcessDef(c, src, repoID, relPath, owner, ownerID, opts, entities, relations, nil)
		}
	}
}

func pythonProcessDef(def *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation, decorators []string) {
	name := nodeText(def.ChildByFieldName("name"), src)
	if name == "" {
		return
	}
	qname := owner + "." + name
	switch def.Type() {
	case "function_definition":
		sig := pythonFuncSig(def, src)
		body := ""
		if opts.IncludeBody {
			if b := def.ChildByFieldName("body"); b != nil {
				body = nodeText(b, src)
			}
		}
		md := map[string]string{"qualified_name": qname, "module": pythonModulePath(relPath)}
		if owner != pythonModulePath(relPath) {
			md["is_method"] = "true"
			md["receiver"] = owner
		}
		if len(decorators) > 0 {
			md["decorators"] = strings.Join(decorators, ",")
		}
		fid := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
		*entities = append(*entities, model.CodeEntity{
			ID:        fid,
			RepoID:    repoID,
			Type:      model.EntityTypeFunction,
			Name:      name,
			FilePath:  filepath.ToSlash(relPath),
			Language:  "python",
			StartLine: int(def.StartPoint().Row) + 1,
			EndLine:   int(def.EndPoint().Row) + 1,
			Signature: sig,
			DocString: pythonDocstring(def, src),
			Body:      body,
			Metadata:  md,
		})
		*relations = append(*relations, model.CodeRelation{
			SourceID: ownerID, TargetID: fid, Type: model.RelationContains, Weight: 1.0,
		})

	case "class_definition":
		sig := pythonClassHeader(def, src)
		body := ""
		if opts.IncludeBody {
			if b := def.ChildByFieldName("body"); b != nil {
				body = nodeText(b, src)
			}
		}
		cid := EntityID(repoID, relPath, string(model.EntityTypeClass), qname, sig)
		md := map[string]string{"qualified_name": qname, "module": pythonModulePath(relPath)}
		if len(decorators) > 0 {
			md["decorators"] = strings.Join(decorators, ",")
		}
		*entities = append(*entities, model.CodeEntity{
			ID:        cid,
			RepoID:    repoID,
			Type:      model.EntityTypeClass,
			Name:      name,
			FilePath:  filepath.ToSlash(relPath),
			Language:  "python",
			StartLine: int(def.StartPoint().Row) + 1,
			EndLine:   int(def.EndPoint().Row) + 1,
			Signature: sig,
			DocString: pythonDocstring(def, src),
			Body:      body,
			Metadata:  md,
		})
		*relations = append(*relations, model.CodeRelation{
			SourceID: ownerID, TargetID: cid, Type: model.RelationContains, Weight: 1.0,
		})
		for _, base := range pythonBases(def, src) {
			tid := EntityID(repoID, "@types/"+base, string(model.EntityTypeClass), base, "")
			*entities = append(*entities, model.CodeEntity{
				ID: tid, RepoID: repoID, Type: model.EntityTypeClass,
				Name: base, FilePath: "@types/" + base, Language: "python",
				StartLine: 1, EndLine: 1,
				Metadata: map[string]string{"qualified_name": base, "synthetic": "true"},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: cid, TargetID: tid, Type: model.RelationExtends, Weight: 1.0, Context: base,
			})
		}
		if body := def.ChildByFieldName("body"); body != nil {
			pythonWalk(body, src, repoID, relPath, qname, cid, opts, entities, relations)
		}
	}
}

func pythonFuncSig(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func pythonClassHeader(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func pythonBases(node *sitter.Node, src []byte) []string {
	args := node.ChildByFieldName("superclasses")
	if args == nil {
		return nil
	}
	var out []string
	for i := 0; i < int(args.NamedChildCount()); i++ {
		c := args.NamedChild(i)
		if t := nodeText(c, src); t != "" {
			out = append(out, strings.TrimSpace(t))
		}
	}
	return out
}

func pythonImports(root *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		switch c.Type() {
		case "import_statement":
			for j := 0; j < int(c.NamedChildCount()); j++ {
				cc := c.NamedChild(j)
				if cc.Type() == "dotted_name" || cc.Type() == "aliased_import" {
					if cc.Type() == "aliased_import" {
						if name := cc.ChildByFieldName("name"); name != nil {
							out = append(out, nodeText(name, src))
						}
					} else {
						out = append(out, nodeText(cc, src))
					}
				}
			}
		case "import_from_statement":
			mod := c.ChildByFieldName("module_name")
			if mod != nil {
				out = append(out, nodeText(mod, src))
			}
		}
	}
	return out
}

func pythonDocstring(def *sitter.Node, src []byte) string {
	body := def.ChildByFieldName("body")
	if body == nil || body.NamedChildCount() == 0 {
		return ""
	}
	first := body.NamedChild(0)
	if first.Type() != "expression_statement" || first.NamedChildCount() == 0 {
		return ""
	}
	str := first.NamedChild(0)
	if str.Type() != "string" {
		return ""
	}
	t := nodeText(str, src)
	t = strings.Trim(t, "\"'")
	return strings.TrimSpace(t)
}

func pythonDecorators(node *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() == "decorator" {
			out = append(out, strings.TrimPrefix(strings.TrimSpace(nodeText(c, src)), "@"))
		}
	}
	return out
}

// pythonModulePath converts a repo-relative path to a dotted module path.
// For codekg purposes we don't actually traverse __init__.py ancestors at
// parse time (the parser only sees one file); we approximate with the
// directory chain. This is enough for stable qualified names within a repo.
func pythonModulePath(relPath string) string {
	rel := filepath.ToSlash(relPath)
	rel = strings.TrimSuffix(rel, ".py")
	parts := strings.Split(rel, "/")
	if len(parts) > 0 && parts[len(parts)-1] == "__init__" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, ".")
}
