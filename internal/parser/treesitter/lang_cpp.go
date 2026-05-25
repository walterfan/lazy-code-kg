//go:build !codekg_no_cpp

package treesitter

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/cpp"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

// CPPParser implements parser.LanguageParser for C++ sources.
//
// Qualified names: namespace::Class::method
// Relations:       CONTAINS, IMPORTS (from #include), EXTENDS (public inheritance)
type CPPParser struct{}

func NewCPPParser() *CPPParser        { return &CPPParser{} }
func (p *CPPParser) Language() string { return "cpp" }
func (p *CPPParser) Extensions() []string {
	return []string{".cpp", ".cc", ".cxx", ".hpp", ".hh", ".h"}
}
func (p *CPPParser) Relations() []model.RelationType {
	return []model.RelationType{model.RelationContains, model.RelationImports, model.RelationExtends}
}

func cppParsers() []parser.LanguageParser { return []parser.LanguageParser{NewCPPParser()} }

func (p *CPPParser) ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts parser.ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	ts := sitter.NewParser()
	ts.SetLanguage(cpp.GetLanguage())
	tree, err := ts.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, nil, fmt.Errorf("cpp parse: %w", err)
	}
	defer tree.Close()
	root := tree.RootNode()

	fileQName := filepath.ToSlash(relPath)
	fileID := EntityID(repoID, relPath, string(model.EntityTypeFile), fileQName, "")
	fileEntity := model.CodeEntity{
		ID:        fileID,
		RepoID:    repoID,
		Type:      model.EntityTypeFile,
		Name:      filepath.Base(relPath),
		FilePath:  filepath.ToSlash(relPath),
		Language:  "cpp",
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Metadata:  map[string]string{"qualified_name": fileQName},
	}
	entities := []model.CodeEntity{fileEntity}
	var relations []model.CodeRelation

	for _, inc := range cppIncludes(root, src) {
		pid := EntityID(repoID, "@imports/"+inc, string(model.EntityTypePackage), inc, "")
		entities = append(entities, model.CodeEntity{
			ID: pid, RepoID: repoID, Type: model.EntityTypePackage,
			Name: inc, FilePath: "@imports/" + inc, Language: "cpp",
			StartLine: 1, EndLine: 1,
			Metadata: map[string]string{"qualified_name": inc, "synthetic": "true"},
		})
		relations = append(relations, model.CodeRelation{
			SourceID: fileID, TargetID: pid, Type: model.RelationImports, Weight: 1.0, Context: inc,
		})
	}

	cppWalk(root, src, repoID, relPath, "", fileID, opts, &entities, &relations)
	return entities, relations, nil
}

func cppWalk(node *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		switch c.Type() {
		case "namespace_definition":
			name := nodeText(c.ChildByFieldName("name"), src)
			qname := joinCPPQName(owner, name)
			if body := c.ChildByFieldName("body"); body != nil {
				cppWalk(body, src, repoID, relPath, qname, ownerID, opts, entities, relations)
			}

		case "class_specifier", "struct_specifier":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinCPPQName(owner, name)
			sig := cppHeader(c, src)
			kind := model.EntityTypeClass
			if c.Type() == "struct_specifier" {
				kind = model.EntityTypeStruct
			}
			body := ""
			if opts.IncludeBody {
				if b := c.ChildByFieldName("body"); b != nil {
					body = nodeText(b, src)
				}
			}
			cid := EntityID(repoID, relPath, string(kind), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID: cid, RepoID: repoID, Type: kind, Name: name,
				FilePath: filepath.ToSlash(relPath), Language: "cpp",
				StartLine: int(c.StartPoint().Row) + 1, EndLine: int(c.EndPoint().Row) + 1,
				Signature: sig, Body: body,
				Metadata: map[string]string{"qualified_name": qname},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: cid, Type: model.RelationContains, Weight: 1.0,
			})

			for _, base := range cppBaseClasses(c, src) {
				tid := EntityID(repoID, "@types/"+base, string(model.EntityTypeClass), base, "")
				*entities = append(*entities, model.CodeEntity{
					ID: tid, RepoID: repoID, Type: model.EntityTypeClass,
					Name: base, FilePath: "@types/" + base, Language: "cpp",
					StartLine: 1, EndLine: 1,
					Metadata: map[string]string{"qualified_name": base, "synthetic": "true"},
				})
				*relations = append(*relations, model.CodeRelation{
					SourceID: cid, TargetID: tid, Type: model.RelationExtends, Weight: 1.0, Context: base,
				})
			}

			if body := c.ChildByFieldName("body"); body != nil {
				cppClassMembers(body, src, repoID, relPath, qname, cid, opts, entities, relations)
				cppWalk(body, src, repoID, relPath, qname, cid, opts, entities, relations)
			}

		case "function_definition":
			cppEmitFunction(c, src, repoID, relPath, owner, ownerID, opts, entities, relations)

		case "declaration":
			// Free function declarations like `int Add(int a, int b);`.
			if d := cppFunctionDeclarator(c); d != nil {
				cppEmitFunctionFromDecl(c, d, src, repoID, relPath, owner, ownerID, entities, relations)
			}

		case "enum_specifier":
			name := nodeText(c.ChildByFieldName("name"), src)
			if name == "" {
				continue
			}
			qname := joinCPPQName(owner, name)
			sig := strings.TrimSpace(nodeText(c, src))
			eid := EntityID(repoID, relPath, string(model.EntityTypeStruct), qname, sig)
			*entities = append(*entities, model.CodeEntity{
				ID: eid, RepoID: repoID, Type: model.EntityTypeStruct, Name: name,
				FilePath: filepath.ToSlash(relPath), Language: "cpp",
				StartLine: int(c.StartPoint().Row) + 1, EndLine: int(c.EndPoint().Row) + 1,
				Signature: sig,
				Metadata:  map[string]string{"qualified_name": qname, "kind": "enum"},
			})
			*relations = append(*relations, model.CodeRelation{
				SourceID: ownerID, TargetID: eid, Type: model.RelationContains, Weight: 1.0,
			})
		}
	}
}

func cppClassMembers(body *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	for i := 0; i < int(body.NamedChildCount()); i++ {
		c := body.NamedChild(i)
		switch c.Type() {
		case "function_definition":
			cppEmitFunction(c, src, repoID, relPath, owner, ownerID, opts, entities, relations)
		case "field_declaration":
			if d := cppFunctionDeclarator(c); d != nil {
				cppEmitFunctionFromDecl(c, d, src, repoID, relPath, owner, ownerID, entities, relations)
			}
		}
	}
}

func cppEmitFunction(node *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, opts parser.ParseOptions, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	d := cppFunctionDeclarator(node)
	if d == nil {
		return
	}
	name := cppDeclaratorName(d, src)
	if name == "" {
		return
	}
	qname := joinCPPQName(owner, name)
	sig := cppHeader(node, src)
	body := ""
	if opts.IncludeBody {
		if b := node.ChildByFieldName("body"); b != nil {
			body = nodeText(b, src)
		}
	}
	fid := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
	*entities = append(*entities, model.CodeEntity{
		ID: fid, RepoID: repoID, Type: model.EntityTypeFunction, Name: name,
		FilePath: filepath.ToSlash(relPath), Language: "cpp",
		StartLine: int(node.StartPoint().Row) + 1, EndLine: int(node.EndPoint().Row) + 1,
		Signature: sig, Body: body,
		Metadata: map[string]string{
			"qualified_name": qname,
			"is_method":      cppIsMethod(owner),
			"receiver":       owner,
		},
	})
	*relations = append(*relations, model.CodeRelation{
		SourceID: ownerID, TargetID: fid, Type: model.RelationContains, Weight: 1.0,
	})
}

func cppEmitFunctionFromDecl(decl, declarator *sitter.Node, src []byte, repoID, relPath, owner, ownerID string, entities *[]model.CodeEntity, relations *[]model.CodeRelation) {
	name := cppDeclaratorName(declarator, src)
	if name == "" {
		return
	}
	qname := joinCPPQName(owner, name)
	sig := strings.TrimSpace(nodeText(decl, src))
	fid := EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, sig)
	*entities = append(*entities, model.CodeEntity{
		ID: fid, RepoID: repoID, Type: model.EntityTypeFunction, Name: name,
		FilePath: filepath.ToSlash(relPath), Language: "cpp",
		StartLine: int(decl.StartPoint().Row) + 1, EndLine: int(decl.EndPoint().Row) + 1,
		Signature: sig,
		Metadata: map[string]string{
			"qualified_name": qname,
			"is_method":      cppIsMethod(owner),
			"receiver":       owner,
			"is_declaration": "true",
		},
	})
	*relations = append(*relations, model.CodeRelation{
		SourceID: ownerID, TargetID: fid, Type: model.RelationContains, Weight: 1.0,
	})
}

func cppFunctionDeclarator(node *sitter.Node) *sitter.Node {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() == "function_declarator" {
			return c
		}
		if c.Type() == "pointer_declarator" || c.Type() == "reference_declarator" {
			if inner := cppFunctionDeclarator(c); inner != nil {
				return inner
			}
		}
	}
	return nil
}

func cppDeclaratorName(d *sitter.Node, src []byte) string {
	declarator := d.ChildByFieldName("declarator")
	if declarator == nil {
		for i := 0; i < int(d.NamedChildCount()); i++ {
			c := d.NamedChild(i)
			if c.Type() == "identifier" || c.Type() == "field_identifier" || c.Type() == "qualified_identifier" || c.Type() == "destructor_name" || c.Type() == "operator_name" {
				return nodeText(c, src)
			}
		}
		return ""
	}
	switch declarator.Type() {
	case "identifier", "field_identifier", "destructor_name", "operator_name":
		return nodeText(declarator, src)
	case "qualified_identifier":
		return nodeText(declarator, src)
	}
	return nodeText(declarator, src)
}

func cppBaseClasses(node *sitter.Node, src []byte) []string {
	var bases *sitter.Node
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c.Type() == "base_class_clause" {
			bases = c
			break
		}
	}
	if bases == nil {
		return nil
	}
	var out []string
	for i := 0; i < int(bases.NamedChildCount()); i++ {
		c := bases.NamedChild(i)
		if c.Type() == "type_identifier" || c.Type() == "qualified_identifier" || c.Type() == "template_type" {
			out = append(out, strings.TrimSpace(nodeText(c, src)))
		}
	}
	return out
}

func cppIncludes(root *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() != "preproc_include" {
			continue
		}
		path := c.ChildByFieldName("path")
		if path == nil {
			continue
		}
		raw := nodeText(path, src)
		raw = strings.Trim(raw, "<>\"")
		if raw != "" {
			out = append(out, raw)
		}
	}
	return out
}

func cppHeader(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	return strings.TrimSpace(string(src[node.StartByte():end]))
}

func cppIsMethod(owner string) string {
	if owner == "" {
		return "false"
	}
	return "true"
}

func joinCPPQName(owner, name string) string {
	if owner == "" {
		return name
	}
	return owner + "::" + name
}
