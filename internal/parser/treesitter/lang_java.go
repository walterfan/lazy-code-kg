//go:build !codekg_no_java

package treesitter

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/java"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

// JavaParser implements parser.LanguageParser for Java sources.
//
// Qualified names: <fqn-package>.<Class>[.<Inner>][.<method>]
// Relations:       CONTAINS, IMPORTS, EXTENDS, IMPLEMENTS
type JavaParser struct{}

func NewJavaParser() *JavaParser       { return &JavaParser{} }
func (p *JavaParser) Language() string { return "java" }
func (p *JavaParser) Extensions() []string {
	return []string{".java"}
}
func (p *JavaParser) Relations() []model.RelationType {
	return []model.RelationType{model.RelationContains, model.RelationImports, model.RelationExtends, model.RelationImplements}
}

func javaParsers() []parser.LanguageParser { return []parser.LanguageParser{NewJavaParser()} }

func (p *JavaParser) ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts parser.ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	ts := sitter.NewParser()
	ts.SetLanguage(java.GetLanguage())
	tree, err := ts.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, nil, fmt.Errorf("java parse: %w", err)
	}
	defer tree.Close()
	root := tree.RootNode()

	pkg := javaPackage(root, src)
	imports := javaImports(root, src)

	fileQName := strings.TrimSuffix(pkg+"."+filepath.Base(relPath), ".")
	fileID := EntityID(repoID, relPath, string(model.EntityTypeFile), fileQName, "")
	fileEntity := model.CodeEntity{
		ID:        fileID,
		RepoID:    repoID,
		Type:      model.EntityTypeFile,
		Name:      filepath.Base(relPath),
		FilePath:  filepath.ToSlash(relPath),
		Language:  "java",
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Metadata:  map[string]string{"package": pkg, "qualified_name": fileQName},
	}
	entities := []model.CodeEntity{fileEntity}
	var relations []model.CodeRelation

	for _, imp := range imports {
		pkgID := EntityID(repoID, "@imports/"+imp, string(model.EntityTypePackage), imp, "")
		entities = append(entities, model.CodeEntity{
			ID: pkgID, RepoID: repoID, Type: model.EntityTypePackage,
			Name: imp, FilePath: "@imports/" + imp, Language: "java",
			StartLine: 1, EndLine: 1,
			Metadata: map[string]string{"qualified_name": imp, "synthetic": "true"},
		})
		relations = append(relations, model.CodeRelation{
			SourceID: fileID, TargetID: pkgID, Type: model.RelationImports, Weight: 1.0, Context: imp,
		})
	}

	// Walk top-level types and recurse into nested ones.
	var walkTypes func(node *sitter.Node, owner string, ownerID string)
	walkTypes = func(node *sitter.Node, owner string, ownerID string) {
		for i := 0; i < int(node.NamedChildCount()); i++ {
			c := node.NamedChild(i)
			switch c.Type() {
			case "class_declaration", "interface_declaration", "enum_declaration", "record_declaration":
				name := nodeText(c.ChildByFieldName("name"), src)
				if name == "" {
					continue
				}
				qname := joinJavaQName(owner, name)
				kind := model.EntityTypeClass
				if c.Type() == "interface_declaration" {
					kind = model.EntityTypeInterface
				}
				sig := javaTypeHeader(c, src)
				body := ""
				if opts.IncludeBody {
					if b := c.ChildByFieldName("body"); b != nil {
						body = nodeText(b, src)
					}
				}
				typeID := EntityID(repoID, relPath, string(kind), qname, sig)
				entities = append(entities, model.CodeEntity{
					ID:        typeID,
					RepoID:    repoID,
					Type:      kind,
					Name:      name,
					FilePath:  filepath.ToSlash(relPath),
					Language:  "java",
					StartLine: int(c.StartPoint().Row) + 1,
					EndLine:   int(c.EndPoint().Row) + 1,
					Signature: sig,
					Body:      body,
					Metadata:  map[string]string{"package": pkg, "qualified_name": qname},
				})
				relations = append(relations, model.CodeRelation{
					SourceID: ownerID, TargetID: typeID, Type: model.RelationContains, Weight: 1.0,
				})

				for _, base := range javaSupertypes(c, src) {
					targetID := EntityID(repoID, "@types/"+base, string(model.EntityTypeClass), base, "")
					entities = append(entities, model.CodeEntity{
						ID: targetID, RepoID: repoID, Type: model.EntityTypeClass,
						Name: base, FilePath: "@types/" + base, Language: "java",
						StartLine: 1, EndLine: 1,
						Metadata: map[string]string{"qualified_name": base, "synthetic": "true"},
					})
					relations = append(relations, model.CodeRelation{
						SourceID: typeID, TargetID: targetID, Type: model.RelationExtends, Weight: 1.0, Context: base,
					})
				}
				for _, iface := range javaInterfaces(c, src) {
					targetID := EntityID(repoID, "@types/"+iface, string(model.EntityTypeInterface), iface, "")
					entities = append(entities, model.CodeEntity{
						ID: targetID, RepoID: repoID, Type: model.EntityTypeInterface,
						Name: iface, FilePath: "@types/" + iface, Language: "java",
						StartLine: 1, EndLine: 1,
						Metadata: map[string]string{"qualified_name": iface, "synthetic": "true"},
					})
					relations = append(relations, model.CodeRelation{
						SourceID: typeID, TargetID: targetID, Type: model.RelationImplements, Weight: 1.0, Context: iface,
					})
				}

				if body := c.ChildByFieldName("body"); body != nil {
					javaWalkMembers(body, src, repoID, relPath, pkg, qname, typeID, opts, &entities, &relations)
					walkTypes(body, qname, typeID)
				}
			}
		}
	}
	walkTypes(root, pkg, fileID)

	return entities, relations, nil
}

func javaWalkMembers(body *sitter.Node, src []byte, repoID, relPath, pkg, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(body.NamedChildCount()); i++ {
		c := body.NamedChild(i)
		switch c.Type() {
		case "method_declaration", "constructor_declaration":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			sig := javaMethodHeader(c, src)
			qname := owner + "." + name
			methodID := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
			body := ""
			if opts.IncludeBody {
				if b := c.ChildByFieldName("body"); b != nil {
					body = nodeText(b, src)
				}
			}
			*entities = append(*entities, model.CodeEntity{
				ID:        methodID,
				RepoID:    repoID,
				Type:      model.EntityTypeFunction,
				Name:      name,
				FilePath:  filepath.ToSlash(relPath),
				Language:  "java",
				StartLine: int(c.StartPoint().Row) + 1,
				EndLine:   int(c.EndPoint().Row) + 1,
				Signature: sig,
				Body:      body,
				Metadata: map[string]string{
					"package":        pkg,
					"qualified_name": qname,
					"is_method":      "true",
					"receiver":       owner,
				},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: methodID, Type: model.RelationContains, Weight: 1.0,
			})
		case "field_declaration":
			for _, name := range javaFieldNames(c, src) {
				qname := owner + "." + name
				sig := strings.TrimSpace(nodeText(c, src))
				fid := EntityID(repoID, relPath, string(model.EntityTypeVariable), qname, sig)
				*entities = append(*entities, model.CodeEntity{
					ID:        fid,
					RepoID:    repoID,
					Type:      model.EntityTypeVariable,
					Name:      name,
					FilePath:  filepath.ToSlash(relPath),
					Language:  "java",
					StartLine: int(c.StartPoint().Row) + 1,
					EndLine:   int(c.EndPoint().Row) + 1,
					Signature: sig,
					Metadata:  map[string]string{"package": pkg, "qualified_name": qname, "is_field": "true"},
				})
				*relations = append(*relations, model.CodeRelation{
					SourceID: ownerID, TargetID: fid, Type: model.RelationContains, Weight: 1.0,
				})
			}
		}
	}
}

func javaPackage(root *sitter.Node, src []byte) string {
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() == "package_declaration" {
			for j := 0; j < int(c.NamedChildCount()); j++ {
				cc := c.NamedChild(j)
				if cc.Type() == "scoped_identifier" || cc.Type() == "identifier" {
					return nodeText(cc, src)
				}
			}
		}
	}
	return ""
}

func javaImports(root *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() != "import_declaration" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			cc := c.NamedChild(j)
			if cc.Type() == "scoped_identifier" || cc.Type() == "identifier" || cc.Type() == "asterisk" {
				out = append(out, strings.TrimSpace(nodeText(cc, src)))
				break
			}
		}
	}
	return out
}

func javaTypeHeader(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func javaMethodHeader(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func javaSupertypes(node *sitter.Node, src []byte) []string {
	sup := node.ChildByFieldName("superclass")
	if sup == nil {
		return nil
	}
	var out []string
	for i := 0; i < int(sup.NamedChildCount()); i++ {
		c := sup.NamedChild(i)
		if c.Type() == "type_identifier" || c.Type() == "scoped_type_identifier" || c.Type() == "generic_type" {
			out = append(out, strings.TrimSpace(nodeText(c, src)))
		}
	}
	return out
}

func javaInterfaces(node *sitter.Node, src []byte) []string {
	ifaces := node.ChildByFieldName("interfaces")
	if ifaces == nil {
		return nil
	}
	var out []string
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			switch c.Type() {
			case "type_identifier", "scoped_type_identifier", "generic_type":
				out = append(out, strings.TrimSpace(nodeText(c, src)))
			default:
				walk(c)
			}
		}
	}
	walk(ifaces)
	return out
}

func javaFieldNames(node *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() != "variable_declarator" {
			continue
		}
		if name := c.ChildByFieldName("name"); name != nil {
			out = append(out, nodeText(name, src))
		}
	}
	return out
}

func joinJavaQName(owner, name string) string {
	if owner == "" {
		return name
	}
	return owner + "." + name
}
