package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

// Formulas are a small, safe subset of expressions:
//
//	numbers, field keys, + - * /, unary minus, ( )
//	duration(from, to)   hours between two HH:MM times (crossing midnight works)
//	round(x, n)          x rounded to n decimals
//	min(a, b, ...)  max(a, b, ...)  abs(x)
//
// expr-lang parses the text. This package walks the tree itself, so the rules
// are exactly the same as in the TypeScript engine.
// If any value a formula needs is empty, the result is empty.

var formulaFuncs = map[string]int{"duration": 2, "round": 2, "min": -1, "max": -1, "abs": 1}

// Formula is a parsed formula.
type Formula struct {
	root ast.Node
	Refs []string // field keys used, sorted, no repeats
}

// ParseFormula parses and checks a formula.
func ParseFormula(src string) (*Formula, error) {
	tree, err := parser.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("cannot read the formula: %v", err)
	}
	refs := map[string]bool{}
	if err := checkNode(tree.Node, refs); err != nil {
		return nil, err
	}
	out := &Formula{root: tree.Node}
	for k := range refs {
		out.Refs = append(out.Refs, k)
	}
	sort.Strings(out.Refs)
	return out, nil
}

func checkNode(n ast.Node, refs map[string]bool) error {
	switch t := n.(type) {
	case *ast.IntegerNode, *ast.FloatNode:
		return nil
	case *ast.IdentifierNode:
		refs[t.Value] = true
		return nil
	case *ast.UnaryNode:
		if t.Operator != "-" && t.Operator != "+" {
			return fmt.Errorf("the sign %q is not allowed", t.Operator)
		}
		return checkNode(t.Node, refs)
	case *ast.BinaryNode:
		switch t.Operator {
		case "+", "-", "*", "/":
		default:
			return fmt.Errorf("the sign %q is not allowed; use + - * /", t.Operator)
		}
		if err := checkNode(t.Left, refs); err != nil {
			return err
		}
		return checkNode(t.Right, refs)
	case *ast.CallNode:
		id, ok := t.Callee.(*ast.IdentifierNode)
		if !ok {
			return fmt.Errorf("only simple function calls are allowed")
		}
		return checkCall(id.Value, t.Arguments, refs)
	case *ast.BuiltinNode:
		return checkCall(t.Name, t.Arguments, refs)
	}
	return fmt.Errorf("this part of the formula is not allowed")
}

func checkCall(name string, args []ast.Node, refs map[string]bool) error {
	want, ok := formulaFuncs[name]
	if !ok {
		return fmt.Errorf("unknown function %q; use duration, round, min, max or abs", name)
	}
	if want >= 0 && len(args) != want {
		return fmt.Errorf("%s needs %d values", name, want)
	}
	if want < 0 && len(args) < 1 {
		return fmt.Errorf("%s needs at least 1 value", name)
	}
	for _, a := range args {
		if err := checkNode(a, refs); err != nil {
			return err
		}
	}
	return nil
}

// Eval runs the formula. env maps field keys to values. ok is false when the result is empty.
func (f *Formula) Eval(env map[string]any) (float64, bool) {
	v, ok := evalNode(f.root, env)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return round6(v), true
}

func evalNode(n ast.Node, env map[string]any) (float64, bool) {
	switch t := n.(type) {
	case *ast.IntegerNode:
		return float64(t.Value), true
	case *ast.FloatNode:
		return t.Value, true
	case *ast.IdentifierNode:
		return toNumber(env[t.Value])
	case *ast.UnaryNode:
		v, ok := evalNode(t.Node, env)
		if t.Operator == "-" {
			v = -v
		}
		return v, ok
	case *ast.BinaryNode:
		a, ok1 := evalNode(t.Left, env)
		b, ok2 := evalNode(t.Right, env)
		if !ok1 || !ok2 {
			return 0, false
		}
		switch t.Operator {
		case "+":
			return a + b, true
		case "-":
			return a - b, true
		case "*":
			return a * b, true
		case "/":
			if b == 0 {
				return 0, false
			}
			return a / b, true
		}
	case *ast.CallNode:
		return evalCall(t.Callee.(*ast.IdentifierNode).Value, t.Arguments, env)
	case *ast.BuiltinNode:
		return evalCall(t.Name, t.Arguments, env)
	}
	return 0, false
}

func evalCall(name string, args []ast.Node, env map[string]any) (float64, bool) {
	if name == "duration" {
		a, okA := args[0].(*ast.IdentifierNode)
		b, okB := args[1].(*ast.IdentifierNode)
		if !okA || !okB {
			return 0, false
		}
		return durationHours(env[a.Value], env[b.Value])
	}
	vals := make([]float64, len(args))
	for i, a := range args {
		v, ok := evalNode(a, env)
		if !ok {
			return 0, false
		}
		vals[i] = v
	}
	switch name {
	case "round":
		p := math.Pow(10, math.Round(vals[1]))
		return math.Round(vals[0]*p) / p, true
	case "abs":
		return math.Abs(vals[0]), true
	case "min":
		m := vals[0]
		for _, v := range vals[1:] {
			m = math.Min(m, v)
		}
		return m, true
	case "max":
		m := vals[0]
		for _, v := range vals[1:] {
			m = math.Max(m, v)
		}
		return m, true
	}
	return 0, false
}
