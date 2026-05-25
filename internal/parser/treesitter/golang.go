package treesitter

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"

	"github.com/walterfan/lazy-rabbit-coder/internal/model"
	"github.com/walterfan/lazy-rabbit-coder/internal/parser"
)

// GoParser is the tree-sitter-backed Go LanguageParser. It is stateless;
// the indexer threads repoID through ParseSource so a single parser
// instance can serve every repo registered in one process.
type GoParser struct{}

// NewGoParser returns a Go parser ready to register.
func NewGoParser() *GoParser { return &GoParser{} }

func (p *GoParser) Language() string     { return "go" }
func (p *GoParser) Extensions() []string { return []string{".go"} }
func (p *GoParser) Relations() []model.RelationType {
	return []model.RelationType{model.RelationContains, model.RelationImports}
}

// ParseSource implements parser.LanguageParser.
func (p *GoParser) ParseSource(ctx context.Context, repoID, relPath string, src []byte, opts parser.ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error) {
	ts := sitter.NewParser()
	ts.SetLanguage(golang.GetLanguage())
	tree, err := ts.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, nil, fmt.Errorf("tree-sitter parse: %w", err)
	}
	defer tree.Close()
	root := tree.RootNode()

	pkgName := findPackageName(root, src)
	if pkgName == "" {
		pkgName = "main"
	}

	var entities []model.CodeEntity
	var relations []model.CodeRelation

	// File entity (always emitted; serves as CONTAINS/IMPORTS source).
	fileQName := pkgName + "/" + filepath.ToSlash(relPath)
	fileID := EntityID(repoID, relPath, string(model.EntityTypeFile), fileQName, "")
	fileEntity := model.CodeEntity{
		ID:        fileID,
		RepoID:    repoID,
		Type:      model.EntityTypeFile,
		Name:      filepath.Base(relPath),
		FilePath:  filepath.ToSlash(relPath),
		Language:  "go",
		StartLine: 1,
		EndLine:   int(root.EndPoint().Row) + 1,
		Metadata:  map[string]string{"package": pkgName, "qualified_name": fileQName},
	}
	entities = append(entities, fileEntity)

	// Imports → IMPORTS relation to a synthetic package entity.
	for _, imp := range collectImports(root, src) {
		pkgImportPath := imp
		pkgID := EntityID(repoID, "@imports/"+pkgImportPath, string(model.EntityTypePackage), pkgImportPath, "")
		pkgEntity := model.CodeEntity{
			ID:        pkgID,
			RepoID:    repoID,
			Type:      model.EntityTypePackage,
			Name:      pkgImportPath,
			FilePath:  "@imports/" + pkgImportPath,
			Language:  "go",
			StartLine: 1,
			EndLine:   1,
			Metadata:  map[string]string{"qualified_name": pkgImportPath, "synthetic": "true"},
		}
		entities = append(entities, pkgEntity)
		relations = append(relations, model.CodeRelation{
			SourceID: fileID, TargetID: pkgID, Type: model.RelationImports, Weight: 1.0, Context: pkgImportPath,
		})
	}

	// Walk top-level declarations.
	for i := 0; i < int(root.NamedChildCount()); i++ {
		node := root.NamedChild(i)
		switch node.Type() {
		case "function_declaration":
			e := buildGoFunctionEntity(repoID, node, src, relPath, pkgName, opts)
			entities = append(entities, e)
			relations = append(relations, model.CodeRelation{SourceID: fileID, TargetID: e.ID, Type: model.RelationContains, Weight: 1.0})
		case "method_declaration":
			e := buildGoMethodEntity(repoID, node, src, relPath, pkgName, opts)
			entities = append(entities, e)
			relations = append(relations, model.CodeRelation{SourceID: fileID, TargetID: e.ID, Type: model.RelationContains, Weight: 1.0})
		case "type_declaration":
			ts := buildGoTypeEntities(repoID, node, src, relPath, pkgName, opts)
			for _, e := range ts {
				entities = append(entities, e)
				relations = append(relations, model.CodeRelation{SourceID: fileID, TargetID: e.ID, Type: model.RelationContains, Weight: 1.0})
			}
		case "var_declaration":
			vs := buildGoVarOrConstEntities(repoID, node, src, relPath, pkgName, model.EntityTypeVariable)
			for _, e := range vs {
				entities = append(entities, e)
				relations = append(relations, model.CodeRelation{SourceID: fileID, TargetID: e.ID, Type: model.RelationContains, Weight: 1.0})
			}
		case "const_declaration":
			cs := buildGoVarOrConstEntities(repoID, node, src, relPath, pkgName, model.EntityTypeConstant)
			for _, e := range cs {
				entities = append(entities, e)
				relations = append(relations, model.CodeRelation{SourceID: fileID, TargetID: e.ID, Type: model.RelationContains, Weight: 1.0})
			}
		}
	}

	return entities, relations, nil
}

// --- helpers ---

func nodeText(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	return string(src[n.StartByte():n.EndByte()])
}

func findPackageName(root *sitter.Node, src []byte) string {
	for i := 0; i < int(root.NamedChildCount()); i++ {
		n := root.NamedChild(i)
		if n.Type() == "package_clause" {
			id := n.ChildByFieldName("name")
			if id != nil {
				return nodeText(id, src)
			}
			for j := 0; j < int(n.NamedChildCount()); j++ {
				c := n.NamedChild(j)
				if c.Type() == "package_identifier" || c.Type() == "identifier" {
					return nodeText(c, src)
				}
			}
		}
	}
	return ""
}

func collectImports(root *sitter.Node, src []byte) []string {
	var out []string
	for i := 0; i < int(root.NamedChildCount()); i++ {
		n := root.NamedChild(i)
		if n.Type() != "import_declaration" {
			continue
		}
		var walk func(*sitter.Node)
		walk = func(node *sitter.Node) {
			for j := 0; j < int(node.NamedChildCount()); j++ {
				c := node.NamedChild(j)
				if c.Type() == "interpreted_string_literal" || c.Type() == "raw_string_literal" {
					raw := nodeText(c, src)
					raw = strings.Trim(raw, "\"`")
					if raw != "" {
						out = append(out, raw)
					}
				} else {
					walk(c)
				}
			}
		}
		walk(n)
	}
	return out
}

func buildGoFunctionEntity(repoID string, node *sitter.Node, src []byte, relPath, pkgName string, opts parser.ParseOptions) model.CodeEntity {
	nameNode := node.ChildByFieldName("name")
	name := nodeText(nameNode, src)
	signature := buildGoFuncSignature(node, src)
	doc := nearestDoc(node, src)
	qname := pkgName + "." + name
	body := ""
	if opts.IncludeBody {
		if b := node.ChildByFieldName("body"); b != nil {
			body = nodeText(b, src)
		}
	}
	return model.CodeEntity{
		ID:        EntityID(repoID, relPath, string(model.EntityTypeFunction), qname, signature),
		RepoID:    repoID,
		Type:      model.EntityTypeFunction,
		Name:      name,
		FilePath:  filepath.ToSlash(relPath),
		Language:  "go",
		StartLine: int(node.StartPoint().Row) + 1,
		EndLine:   int(node.EndPoint().Row) + 1,
		Signature: signature,
		DocString: doc,
		Body:      body,
		Metadata:  map[string]string{"package": pkgName, "qualified_name": qname},
	}
}

func buildGoMethodEntity(repoID string, node *sitter.Node, src []byte, relPath, pkgName string, opts parser.ParseOptions) model.CodeEntity {
	nameNode := node.ChildByFieldName("name")
	name := nodeText(nameNode, src)
	receiverType := extractGoReceiverType(node, src)
	signature := buildGoFuncSignature(node, src)
	doc := nearestDoc(node, src)
	qname := pkgName + "." + receiverType + "." + name
	body := ""
	if opts.IncludeBody {
		if b := node.ChildByFieldName("body"); b != nil {
			body = nodeText(b, src)
		}
	}
	return model.CodeEntity{
		ID:        EntityID(repoID, relPath, "method", qname, signature),
		RepoID:    repoID,
		Type:      model.EntityTypeFunction, // tier-1 model has no method kind; metadata distinguishes.
		Name:      name,
		FilePath:  filepath.ToSlash(relPath),
		Language:  "go",
		StartLine: int(node.StartPoint().Row) + 1,
		EndLine:   int(node.EndPoint().Row) + 1,
		Signature: signature,
		DocString: doc,
		Body:      body,
		Metadata: map[string]string{
			"package":        pkgName,
			"qualified_name": qname,
			"receiver":       receiverType,
			"is_method":      "true",
		},
	}
}

func extractGoReceiverType(node *sitter.Node, src []byte) string {
	recv := node.ChildByFieldName("receiver")
	if recv == nil {
		return ""
	}
	var walk func(*sitter.Node) string
	walk = func(n *sitter.Node) string {
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			switch c.Type() {
			case "type_identifier":
				return nodeText(c, src)
			case "pointer_type":
				if r := walk(c); r != "" {
					return r
				}
			case "parameter_declaration":
				if r := walk(c); r != "" {
					return r
				}
			}
		}
		return ""
	}
	return walk(recv)
}

func buildGoFuncSignature(node *sitter.Node, src []byte) string {
	body := node.ChildByFieldName("body")
	end := node.EndByte()
	if body != nil {
		end = body.StartByte()
	}
	sig := string(src[node.StartByte():end])
	return strings.TrimSpace(sig)
}

func buildGoTypeEntities(repoID string, node *sitter.Node, src []byte, relPath, pkgName string, opts parser.ParseOptions) []model.CodeEntity {
	var out []model.CodeEntity
	for i := 0; i < int(node.NamedChildCount()); i++ {
		spec := node.NamedChild(i)
		if spec.Type() != "type_spec" {
			continue
		}
		nameNode := spec.ChildByFieldName("name")
		typeNode := spec.ChildByFieldName("type")
		if nameNode == nil || typeNode == nil {
			continue
		}
		name := nodeText(nameNode, src)
		qname := pkgName + "." + name
		signature := nodeText(spec, src)

		var kind model.EntityType
		switch typeNode.Type() {
		case "struct_type":
			kind = model.EntityTypeStruct
		case "interface_type":
			kind = model.EntityTypeInterface
		default:
			kind = model.EntityTypeStruct
		}

		body := ""
		if opts.IncludeBody {
			body = nodeText(typeNode, src)
		}

		out = append(out, model.CodeEntity{
			ID:        EntityID(repoID, relPath, string(kind), qname, signature),
			RepoID:    repoID,
			Type:      kind,
			Name:      name,
			FilePath:  filepath.ToSlash(relPath),
			Language:  "go",
			StartLine: int(spec.StartPoint().Row) + 1,
			EndLine:   int(spec.EndPoint().Row) + 1,
			Signature: strings.TrimSpace(signature),
			DocString: nearestDoc(node, src),
			Body:      body,
			Metadata:  map[string]string{"package": pkgName, "qualified_name": qname},
		})
	}
	return out
}

func buildGoVarOrConstEntities(repoID string, node *sitter.Node, src []byte, relPath, pkgName string, kind model.EntityType) []model.CodeEntity {
	var out []model.CodeEntity
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			if c.Type() == "var_spec" || c.Type() == "const_spec" {
				nameNode := c.ChildByFieldName("name")
				if nameNode == nil {
					for j := 0; j < int(c.NamedChildCount()); j++ {
						id := c.NamedChild(j)
						if id.Type() == "identifier" {
							addOneGoVar(repoID, &out, id, c, src, relPath, pkgName, kind)
						}
					}
					continue
				}
				addOneGoVar(repoID, &out, nameNode, c, src, relPath, pkgName, kind)
			} else {
				walk(c)
			}
		}
	}
	walk(node)
	return out
}

func addOneGoVar(repoID string, out *[]model.CodeEntity, idNode, specNode *sitter.Node, src []byte, relPath, pkgName string, kind model.EntityType) {
	name := nodeText(idNode, src)
	if name == "" || name == "_" {
		return
	}
	qname := pkgName + "." + name
	sig := strings.TrimSpace(nodeText(specNode, src))
	*out = append(*out, model.CodeEntity{
		ID:        EntityID(repoID, relPath, string(kind), qname, sig),
		RepoID:    repoID,
		Type:      kind,
		Name:      name,
		FilePath:  filepath.ToSlash(relPath),
		Language:  "go",
		StartLine: int(specNode.StartPoint().Row) + 1,
		EndLine:   int(specNode.EndPoint().Row) + 1,
		Signature: sig,
		Metadata:  map[string]string{"package": pkgName, "qualified_name": qname},
	})
}

// nearestDoc returns the contiguous comment block immediately preceding node.
func nearestDoc(node *sitter.Node, src []byte) string {
	parent := node.Parent()
	if parent == nil {
		return ""
	}
	var prev *sitter.Node
	for i := 0; i < int(parent.NamedChildCount()); i++ {
		c := parent.NamedChild(i)
		if c.Equal(node) {
			break
		}
		prev = c
	}
	if prev == nil || prev.Type() != "comment" {
		return ""
	}
	var lines []string
	lines = append(lines, strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(nodeText(prev, src), "//"), " ")))
	return strings.Join(lines, "\n")
}
