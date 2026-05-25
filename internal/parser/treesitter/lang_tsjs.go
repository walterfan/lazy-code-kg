//go:build !codekg_no_tsjs

package treesitter

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

// tsjsFlavor binds one logical language to its tree-sitter grammar and the
// extensions the discoverer should route to it.
type tsjsFlavor struct {
	lang    string
	exts    []string
	grammar func() *sitter.Language
}

var tsjsFlavors = []tsjsFlavor{
	{lang: "typescript", exts: []string{".ts"}, grammar: typescript.GetLanguage},
	{lang: "tsx", exts: []string{".tsx"}, grammar: tsx.GetLanguage},
	{lang: "javascript", exts: []string{".js", ".mjs", ".cjs"}, grammar: javascript.GetLanguage},
	{lang: "jsx", exts: []string{".jsx"}, grammar: javascript.GetLanguage},
}

// TSJSParser implements parser.LanguageParser for one TypeScript/JavaScript
// dialect. Multiple instances (one per flavor) register against distinct
// extensions but share parsing logic.
//
// Qualified names: <repo-relative-module-path>::<Class>.<method>
// Relations:       CONTAINS, IMPORTS, EXTENDS, IMPLEMENTS
type TSJSParser struct {
	flavor tsjsFlavor
}

func (p *TSJSParser) Language() string     { return p.flavor.lang }
func (p *TSJSParser) Extensions() []string { return p.flavor.exts }
func (p *TSJSParser) Relations() []model.RelationType {
	return []model.RelationType{model.RelationContains, model.RelationImports, model.RelationExtends, model.RelationImplements}
}

func tsjsParsers() []parser.LanguageParser {
	out := make([]parser.LanguageParser, 0, len(tsjsFlavors))
	for _, f := range tsjsFlavors {
		out = append(out, &TSJSParser{flavor: f})
	}
	return out
}

func (p *TSJSParser) ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts parser.ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	ts := sitter.NewParser()
	ts.SetLanguage(p.flavor.grammar())
	tree, err := ts.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, nil, fmt.Errorf("%s parse: %w", p.flavor.lang, err)
	}
	defer tree.Close()
	root := tree.RootNode()

	module := tsjsModulePath(relPath)
	fileQName := module
	fileID := EntityID(repoID, relPath, string(model.EntityTypeFile), fileQName, "")
	fileEntity := model.CodeEntity{
		ID:        fileID,
		RepoID:    repoID,
		Type:      model.EntityTypeFile,
		Name:      filepath.Base(relPath),
		FilePath:  filepath.ToSlash(relPath),
		Language:  p.flavor.lang,
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Metadata:  map[string]string{"module": module, "qualified_name": fileQName},
	}
	entities := []model.CodeEntity{fileEntity}
	var relations []model.CodeRelation

	for _, imp := range tsjsImports(root, src, relPath) {
		pkgID := EntityID(repoID, "@imports/"+imp, string(model.EntityTypePackage), imp, "")
		entities = append(entities, model.CodeEntity{
			ID: pkgID, RepoID: repoID, Type: model.EntityTypePackage,
			Name: imp, FilePath: "@imports/" + imp, Language: p.flavor.lang,
			StartLine: 1, EndLine: 1,
			Metadata: map[string]string{"qualified_name": imp, "synthetic": "true"},
		})
		relations = append(relations, model.CodeRelation{
			SourceID: fileID, TargetID: pkgID, Type: model.RelationImports, Weight: 1.0, Context: imp,
		})
	}

	tsjsWalk(root, src, repoID, relPath, p.flavor.lang, module, fileID, opts, &entities, &relations)
	return entities, relations, nil
}

func tsjsWalk(node *sitter.Node, src []byte, repoID, relPath, lang, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		switch c.Type() {
		case "export_statement":
			tsjsWalk(c, src, repoID, relPath, lang, owner, ownerID, opts, entities, relations)
		case "class_declaration", "abstract_class_declaration":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinTSJSQName(owner, name)
			sig := tsjsHeader(c, src)
			body := ""
			if opts.IncludeBody {
				if b := c.ChildByFieldName("body"); b != nil {
					body = nodeText(b, src)
				}
			}
			cid := EntityID(repoID, relPath, string(model.EntityTypeClass), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID:        cid,
				RepoID:    repoID,
				Type:      model.EntityTypeClass,
				Name:      name,
				FilePath:  filepath.ToSlash(relPath),
				Language:  lang,
				StartLine: int(c.StartPoint().Row) + 1,
				EndLine:   int(c.EndPoint().Row) + 1,
				Signature: sig,
				Body:      body,
				Metadata:  map[string]string{"qualified_name": qname},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: cid, Type: model.RelationContains, Weight: 1.0,
			})

			if heritage := tsjsClassHeritage(c); heritage != nil {
				for _, base := range tsjsExtends(heritage, src) {
					tid := EntityID(repoID, "@types/"+base, string(model.EntityTypeClass), base, "")
					*entities = append(*entities, syntheticType(repoID, lang, base, model.EntityTypeClass))
					*relations = append(*relations, model.CodeRelation{
						SourceID: cid, TargetID: tid, Type: model.RelationExtends, Weight: 1.0, Context: base,
					})
				}
				for _, iface := range tsjsImplements(heritage, src) {
					tid := EntityID(repoID, "@types/"+iface, string(model.EntityTypeInterface), iface, "")
					*entities = append(*entities, syntheticType(repoID, lang, iface, model.EntityTypeInterface))
					*relations = append(*relations, model.CodeRelation{
						SourceID: cid, TargetID: tid, Type: model.RelationImplements, Weight: 1.0, Context: iface,
					})
				}
			}

			if body := c.ChildByFieldName("body"); body != nil {
				tsjsClassMembers(body, src, repoID, relPath, lang, qname, cid, opts, entities, relations)
			}

		case "interface_declaration":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinTSJSQName(owner, name)
			sig := tsjsHeader(c, src)
			iid := EntityID(repoID, relPath, string(model.EntityTypeInterface), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID:        iid,
				RepoID:    repoID,
				Type:      model.EntityTypeInterface,
				Name:      name,
				FilePath:  filepath.ToSlash(relPath),
				Language:  lang,
				StartLine: int(c.StartPoint().Row) + 1,
				EndLine:   int(c.EndPoint().Row) + 1,
				Signature: sig,
				Metadata:  map[string]string{"qualified_name": qname},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: iid, Type: model.RelationContains, Weight: 1.0,
			})

		case "function_declaration":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinTSJSQName(owner, name)
			sig := tsjsHeader(c, src)
			body := ""
			if opts.IncludeBody {
				if b := c.ChildByFieldName("body"); b != nil {
					body = nodeText(b, src)
				}
			}
			fid := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID: fid, RepoID: repoID, Type: model.EntityTypeFunction, Name: name,
				FilePath: filepath.ToSlash(relPath), Language: lang,
				StartLine: int(c.StartPoint().Row) + 1, EndLine: int(c.EndPoint().Row) + 1,
				Signature: sig, Body: body,
				Metadata: map[string]string{"qualified_name": qname},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: fid, Type: model.RelationContains, Weight: 1.0,
			})

		case "type_alias_declaration":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinTSJSQName(owner, name)
			sig := strings.TrimSpace(nodeText(c, src))
			tid := EntityID(repoID, relPath, string(model.EntityTypeStruct), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID: tid, RepoID: repoID, Type: model.EntityTypeStruct, Name: name,
				FilePath: filepath.ToSlash(relPath), Language: lang,
				StartLine: int(c.StartPoint().Row) + 1, EndLine: int(c.EndPoint().Row) + 1,
				Signature: sig,
				Metadata:  map[string]string{"qualified_name": qname, "kind": "type_alias"},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: tid, Type: model.RelationContains, Weight: 1.0,
			})

		case "lexical_declaration", "variable_declaration":
			for _, decl := range tsjsVarDeclarators(c) {
				name := nodeText(decl.ChildByFieldName("name"), src)
				if name == "" {
					continue
				}
				qname := joinTSJSQName(owner, name)
				sig := strings.TrimSpace(nodeText(decl, src))
				vid := EntityID(repoID, relPath, string(model.EntityTypeConstant), qname, sig)
				*entities = append(*entities, model.CodeEntity{
					ID: vid, RepoID: repoID, Type: model.EntityTypeConstant, Name: name,
					FilePath: filepath.ToSlash(relPath), Language: lang,
					StartLine: int(decl.StartPoint().Row) + 1, EndLine: int(decl.EndPoint().Row) + 1,
					Signature: sig,
					Metadata:  map[string]string{"qualified_name": qname},
				})
				*relations = append(*relations, model.CodeRelation{
					SourceID: ownerID, TargetID: vid, Type: model.RelationContains, Weight: 1.0,
				})
			}
		}
	}
}

func tsjsClassMembers(body *sitter.Node, src []byte, repoID, relPath, lang, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(body.NamedChildCount()); i++ {
		c := body.NamedChild(i)
		switch c.Type() {
		case "method_definition", "method_signature":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			sig := tsjsHeader(c, src)
			qname := owner + "." + name
			body := ""
			if opts.IncludeBody {
				if b := c.ChildByFieldName("body"); b != nil {
					body = nodeText(b, src)
				}
			}
			mid := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID: mid, RepoID: repoID, Type: model.EntityTypeFunction, Name: name,
				FilePath: filepath.ToSlash(relPath), Language: lang,
				StartLine: int(c.StartPoint().Row) + 1, EndLine: int(c.EndPoint().Row) + 1,
				Signature: sig, Body: body,
				Metadata: map[string]string{
					"qualified_name": qname,
					"is_method":      "true",
					"receiver":       owner,
				},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: mid, Type: model.RelationContains, Weight: 1.0,
			})
		}
	}
}

func tsjsClassHeritage(node *sitter.Node) *sitter.Node {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() == "class_heritage" {
			return c
		}
	}
	return nil
}

func tsjsExtends(heritage *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(heritage.NamedChildCount()); i++ {
		c := heritage.NamedChild(i)
		if c.Type() == "extends_clause" {
			for j := 0; j < int(c.NamedChildCount()); j++ {
				name := strings.TrimSpace(nodeText(c.NamedChild(j), src))
				if name != "" {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

func tsjsImplements(heritage *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(heritage.NamedChildCount()); i++ {
		c := heritage.NamedChild(i)
		if c.Type() == "implements_clause" {
			for j := 0; j < int(c.NamedChildCount()); j++ {
				name := strings.TrimSpace(nodeText(c.NamedChild(j), src))
				if name != "" {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

func tsjsImports(root *sitter.Node, src []byte, relPath string) []string {
	var out []string
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() != "import_statement" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			cc := c.NamedChild(j)
			if cc.Type() == "string" {
				raw := strings.Trim(nodeText(cc, src), "\"'`")
				if strings.HasPrefix(raw, ".") {
					base := filepath.Dir(filepath.ToSlash(relPath))
					out = append(out, filepath.ToSlash(filepath.Join(base, raw)))
				} else {
					out = append(out, raw)
				}
			}
		}
	}
	return out
}

func tsjsHeader(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func tsjsVarDeclarators(node *sitter.Node) []*sitter.Node {
	var out []*sitter.Node
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() == "variable_declarator" {
			out = append(out, c)
		}
	}
	return out
}

func tsjsModulePath(relPath string) string {
	rel := filepath.ToSlash(relPath)
	for _, ext := range []string{".tsx", ".ts", ".jsx", ".mjs", ".cjs", ".js"} {
		rel = strings.TrimSuffix(rel, ext)
	}
	return rel
}

func joinTSJSQName(owner, name string) string {
	if owner == "" {
		return name
	}
	return owner + "::" + name
}

func syntheticType(repoID, lang, name string, kind model.EntityType) model.CodeEntity {
	return model.CodeEntity{
		ID:        EntityID(repoID, "@types/"+name, string(kind), name, ""),
		RepoID:    repoID,
		Type:      kind,
		Name:      name,
		FilePath:  "@types/" + name,
		Language:  lang,
		StartLine: 1, EndLine: 1,
		Metadata: map[string]string{"qualified_name": name, "synthetic": "true"},
	}
}
