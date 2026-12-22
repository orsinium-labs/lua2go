package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/yuin/gopher-lua/ast"
)

func convertStmt(stdout io.Writer, stmt ast.Stmt) error {
	for range depth {
		emit(stdout, "\t")
	}
	switch st := stmt.(type) {
	case *ast.AssignStmt:
		if depth == 0 {
			emit(stdout, "var ")
		}
		err := convertTuple(stdout, st.Lhs)
		if err != nil {
			return err
		}
		emitted, err := tryEmitAssign(stdout, st)
		if err != nil {
			return err
		}
		if !emitted {
			emit(stdout, " = ")
			err = convertTuple(stdout, st.Rhs)
			if err != nil {
				return err
			}
		}
	case *ast.LocalAssignStmt:
		if len(st.Names) == len(st.Exprs) {
			for i, name := range st.Names {
				if i != 0 {
					emit(stdout, "\n")
					for range depth {
						emit(stdout, "\t")
					}
				}
				emit(stdout, fixReserved(name), " := ")
				err := convertExpr(stdout, st.Exprs[i])
				if err != nil {
					return err
				}
			}
		} else {
			for i, name := range st.Names {
				if i != 0 {
					emit(stdout, ", ")
				}
				emit(stdout, fixReserved(name))
			}
			emit(stdout, " := ")
			err := convertTuple(stdout, st.Exprs)
			if err != nil {
				return err
			}
		}
	case *ast.FuncCallStmt:
		err := convertExpr(stdout, st.Expr)
		if err != nil {
			return err
		}
	case *ast.DoBlockStmt:
		err := convertBlock(stdout, st.Stmts)
		if err != nil {
			return err
		}
	case *ast.WhileStmt:
		emit(stdout, "for ")
		err := convertExpr(stdout, st.Condition)
		if err != nil {
			return err
		}
		err = convertBlock(stdout, st.Stmts)
		if err != nil {
			return err
		}
	case *ast.RepeatStmt:
		emit(stdout, "for firstLoop := true; firstLoop || ")
		err := convertExpr(stdout, st.Condition)
		if err != nil {
			return err
		}
		emit(stdout, "; firstLoop = false")
		err = convertBlock(stdout, st.Stmts)
		if err != nil {
			return err
		}
	case *ast.IfStmt:
		emit(stdout, "if ")
		err := convertExpr(stdout, st.Condition)
		if err != nil {
			return err
		}
		emit(stdout, " ")
		err = convertBlock(stdout, st.Then)
		if err != nil {
			return err
		}
		if len(st.Else) != 0 {
			emit(stdout, " else ")
			isNestedIf := len(st.Else) == 1
			if isNestedIf {
				_, isNestedIf = st.Else[0].(*ast.IfStmt)
			}
			if isNestedIf {
				sub := st.Else[0]
				err := convertStmt(stdout, sub)
				if err != nil {
					return fmt.Errorf("convert %T on line %d: %v", sub, sub.Line(), err)
				}
			} else {
				err := convertBlock(stdout, st.Else)
				if err != nil {
					return err
				}
			}
		}
	case *ast.NumberForStmt:
		emit(stdout, "for ", st.Name, " := ")
		err := convertExpr(stdout, st.Init)
		if err != nil {
			return err
		}
		emit(stdout, "; ", st.Name, " <= ")
		err = convertExpr(stdout, st.Limit)
		if err != nil {
			return err
		}
		if st.Step != nil {
			emit(stdout, "; ", st.Name, " += ")
			err := convertExpr(stdout, st.Step)
			if err != nil {
				return err
			}
			emit(stdout, " ")
		} else {
			emit(stdout, "; ", st.Name, "++ ")
		}
		err = convertBlock(stdout, st.Stmts)
		if err != nil {
			return err
		}
	case *ast.GenericForStmt:
		emit(stdout, "for ")
		if len(st.Names) == 1 {
			emit(stdout, "_, ", st.Names[0])
		} else {
			emit(stdout, strings.Join(st.Names, ", "))
		}
		emit(stdout, " := range ")
		err := convertTuple(stdout, st.Exprs)
		if err != nil {
			return err
		}
		err = convertBlock(stdout, st.Stmts)
		if err != nil {
			return err
		}
	case *ast.FuncDefStmt:
		if st.Name.Method != "" {
			return errors.New("unsupported: method definitions")
		}
		if st.Name.Receiver != nil {
			return errors.New("unsupported: function receiver")
		}
		emit(stdout, "\nfunc ")
		err := convertExpr(stdout, st.Name.Func)
		if err != nil {
			return fmt.Errorf("convert function name: %v", err)
		}
		emit(stdout, "(")
		ex := st.Func
		if len(ex.ParList.Names) != 0 {
			for i, name := range ex.ParList.Names {
				if i != 0 {
					emit(stdout, ", ")
				}
				emit(stdout, fixReserved(name), " any")
			}
		}
		emit(stdout, ") ")
		rt := detectReturnType(st.Func.Stmts)
		if rt != "" {
			emit(stdout, rt, " ")
		}
		err = convertBlock(stdout, ex.Stmts)
		if err != nil {
			return err
		}
	case *ast.ReturnStmt:
		if len(st.Exprs) == 0 {
			emit(stdout, "return")
		} else {
			emit(stdout, "return ")
			err := convertTuple(stdout, st.Exprs)
			if err != nil {
				return err
			}
		}
	case *ast.BreakStmt:
		emit(stdout, "break")
	case *ast.LabelStmt:
		emit(stdout, st.Name, ":")
	case *ast.GotoStmt:
		emit(stdout, "goto ", st.Label)
	default:
		return fmt.Errorf("unsupported statement: %T", st)
	}
	emit(stdout, "\n")
	return nil
}

func tryEmitAssign(stdout io.Writer, st *ast.AssignStmt) (bool, error) {
	if len(st.Lhs) != 1 || len(st.Rhs) != 1 {
		return false, nil
	}
	id, ok := st.Lhs[0].(*ast.IdentExpr)
	if !ok {
		return false, nil
	}
	op, ok := st.Rhs[0].(*ast.ArithmeticOpExpr)
	if !ok {
		return false, nil
	}
	lhs, ok := op.Lhs.(*ast.IdentExpr)
	if !ok {
		return false, nil
	}
	if lhs.Value != id.Value {
		return false, nil
	}

	num, isNum := op.Rhs.(*ast.NumberExpr)
	if isNum && num.Value == "1" {
		if op.Operator == "+" {
			emit(stdout, "++")
			return true, nil
		}
		if op.Operator == "-" {
			emit(stdout, "--")
			return true, nil
		}
	}

	switch op.Operator {
	case "+", "-", "*", "/":
		emit(stdout, " ", op.Operator, "= ")
		err := convertExpr(stdout, op.Rhs)
		return true, err
	}
	return false, nil
}

func detectReturnType(stmts []ast.Stmt) string {
	for _, stmt := range stmts {
		switch st := stmt.(type) {
		case *ast.ReturnStmt:
			if len(st.Exprs) == 0 {
				return ""
			}
			if len(st.Exprs) == 1 {
				return detectExprType(st.Exprs[0])
			}
			return "any"
		case *ast.DoBlockStmt:
			rt := detectReturnType(st.Stmts)
			if rt != "any" {
				return rt
			}
		case *ast.GenericForStmt:
			rt := detectReturnType(st.Stmts)
			if rt != "any" {
				return rt
			}
		case *ast.IfStmt:
			rt := detectReturnType(st.Then)
			if rt != "any" {
				return rt
			}
			rt = detectReturnType(st.Else)
			if rt != "any" {
				return rt
			}
		case *ast.NumberForStmt:
			rt := detectReturnType(st.Stmts)
			if rt != "any" {
				return rt
			}

		case *ast.RepeatStmt:
			rt := detectReturnType(st.Stmts)
			if rt != "any" {
				return rt
			}

		case *ast.WhileStmt:
			rt := detectReturnType(st.Stmts)
			if rt != "any" {
				return rt
			}
		}
	}
	return ""
}

var depth = 0

func convertBlock(stdout io.Writer, stmts []ast.Stmt) error {
	depth++
	emit(stdout, "{\n")
	for _, sub := range stmts {
		err := convertStmt(stdout, sub)
		if err != nil {
			return fmt.Errorf("convert %T on line %d: %v", sub, sub.Line(), err)
		}
	}
	for range depth - 1 {
		emit(stdout, "\t")
	}
	emit(stdout, "}")
	depth--
	return nil
}

func convertTuple(stdout io.Writer, exprs []ast.Expr) error {
	for i, ex := range exprs {
		if i != 0 {
			emit(stdout, ", ")
		}
		err := convertExpr(stdout, ex)
		if err != nil {
			return fmt.Errorf("convert %T: %v", ex, err)
		}
	}
	return nil
}

func fixReserved(t string) string {
	if isReserved(t) {
		return t + "_"
	}
	return t
}

func isReserved(t string) bool {
	// https://go.dev/ref/spec#Keywords
	switch t {
	case "break", "default", "func", "interface", "select",
		"case", "defer", "go", "map", "struct",
		"chan", "else", "goto", "package", "switch",
		"const", "fallthrough", "if", "range", "type",
		"continue", "for", "import", "return", "var":
		return true
	}
	return false
}
