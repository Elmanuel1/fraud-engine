package architecture

import (
	"go/ast"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const mostLines = 200

func TestAFileHoldsAtMost200LinesWithoutItsImports(t *testing.T) {
	for _, file := range production(t) {
		length := strings.Count(file.text, "\n")
		for _, block := range file.tree.Decls {
			if imports, ok := block.(*ast.GenDecl); ok && imports.Tok.String() == "import" {
				length -= file.lines.Position(imports.End()).Line - file.at(imports).Line + 1
			}
		}
		if length > mostLines {
			t.Errorf("%s has %d lines, split it", file.path, length)
		}
	}
}

func TestThereIsNoElse(t *testing.T) {
	for _, file := range production(t) {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if choice, ok := node.(*ast.IfStmt); ok && choice.Else != nil {
				t.Errorf("%s: no else, return early instead", file.at(choice.Else))
			}
			return true
		})
	}
}

func TestNoFindingIsSilenced(t *testing.T) {
	for _, file := range production(t) {
		for _, comment := range file.tree.Comments {
			if slices.ContainsFunc(comment.List, func(line *ast.Comment) bool { return strings.Contains(line.Text, "nolint") }) {
				t.Errorf("%s: fix the code instead of silencing the linter", file.at(comment))
			}
		}
	}
}

var ruleFiles = []string{"account.go", "customer.go", "payment.go", "phone.go"}

func TestEveryRuleIsInARuleFileAndTheRulebook(t *testing.T) {
	var written, listed []string
	for _, file := range production(t) {
		folder, name := filepath.Split(file.path)
		if filepath.Base(folder) != "rules" {
			continue
		}
		if name == "rulebook.go" {
			listed = made(file)
		}
		found := checkers(file)
		if len(found) > 0 && !slices.Contains(ruleFiles, name) {
			t.Errorf("%s: %v must be in one of %v", file.path, found, ruleFiles)
		}
		written = append(written, found...)
	}
	slices.Sort(written)
	slices.Sort(listed)
	if len(listed) == 0 || !slices.Equal(written, listed) {
		t.Errorf("in the rule files: %v\nin the rulebook: %v", written, listed)
	}
}

// made are the types that a file makes a value of, other than exported ones.
func made(file source) (names []string) {
	ast.Inspect(file.tree, func(node ast.Node) bool {
		value, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if of, ok := value.Type.(*ast.Ident); ok && !of.IsExported() {
			names = append(names, of.Name)
		}
		return true
	})
	return names
}

// checkers are the types in a file with a method called Check: each is a rule.
func checkers(file source) (names []string) {
	for _, part := range file.tree.Decls {
		function, ok := part.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name.Name != "Check" {
			continue
		}
		if of, ok := function.Recv.List[0].Type.(*ast.Ident); ok {
			names = append(names, of.Name)
		}
	}
	return names
}
