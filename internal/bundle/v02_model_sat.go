package bundle

import (
	"strings"
	"unicode/utf8"
)

// SAT terms are limited to constants and same-sort aliases. The parser
// retains only definition values, then resolves forward references iteratively.
type axSATParser struct {
	input         string
	offset        int
	tokens, depth uint64
	budget        *axModelBudget
	err           error
}

func (p *axSATParser) read() string {
	if p.err != nil {
		return ""
	}
	for p.offset < len(p.input) {
		switch p.input[p.offset] {
		case ' ', '\t', '\r', '\n':
			p.offset++
			continue
		case ';':
			for p.offset < len(p.input) && p.input[p.offset] != '\r' && p.input[p.offset] != '\n' {
				p.offset++
			}
			continue
		}
		break
	}
	if p.offset == len(p.input) {
		return ""
	}
	start := p.offset
	p.offset++
	if p.input[start] != '(' && p.input[start] != ')' {
		for p.offset < len(p.input) && !strings.ContainsRune("() ;\t\r\n", rune(p.input[p.offset])) {
			p.offset++
		}
	}
	p.tokens++
	if p.tokens > p.budget.limits.Tokens || p.tokens > p.budget.limits.SyntaxNodes/2 {
		p.err = axModelLimit("model token or syntax node budget")
		return ""
	}
	token := p.input[start:p.offset]
	switch token {
	case "(":
		p.depth++
		if p.depth > p.budget.limits.SyntaxDepth {
			p.err = axModelLimit("model syntax depth")
			return ""
		}
	case ")":
		if p.depth == 0 {
			p.err = axBadModel("unbalanced SAT model")
			return ""
		}
		p.depth--
	}
	return token
}

func (p *axSATParser) want(token string) bool { return p.read() == token && p.err == nil }

func (p *axSATParser) fail() error {
	if p.err != nil {
		return p.err
	}
	return axBadModel("invalid or incomplete SAT model")
}

type axModelValue struct{ scalar, alias string }

func (p *axSATParser) value(sort string, sorts map[string]string) axModelValue {
	token := p.read()
	if token == "(" {
		op, arg := p.read(), p.read()
		if sort == "Text" && op == "as" && axTextAtom(arg) && p.want("Text") && p.want(")") {
			p.checkTextAtomDigits(arg)
			return axModelValue{scalar: arg}
		}
		if sort == "Int" && op == "-" && arg != "0" && canonicalUint(arg) && p.want(")") {
			if uint64(len(arg)) > p.budget.limits.IntegerDigits {
				p.err = axModelLimit("model integer digits")
			}
			return axModelValue{scalar: "-" + arg}
		}
		p.err = p.fail()
		return axModelValue{}
	}
	switch sort {
	case "Bool":
		if token == "false" || token == "true" {
			return axModelValue{scalar: token}
		}
	case "Int":
		if canonicalUint(token) {
			if uint64(len(token)) > p.budget.limits.IntegerDigits {
				p.err = axModelLimit("model integer digits")
			}
			return axModelValue{scalar: token}
		}
	case "Text":
		if axTextAtom(token) {
			p.checkTextAtomDigits(token)
			return axModelValue{scalar: token}
		}
	}
	if sorts[token] == sort {
		return axModelValue{alias: token}
	}
	p.err = p.fail()
	return axModelValue{}
}

func (p *axSATParser) checkTextAtomDigits(atom string) {
	if uint64(len(atom)-len("@Text_")) > p.budget.limits.IntegerDigits {
		p.err = axModelLimit("model Text atom digits")
	}
}

func axTextAtom(atom string) bool {
	n, ok := strings.CutPrefix(atom, "@Text_")
	return ok && canonicalUint(n)
}

func axParseSAT(raw []byte, sorts map[string]string, free []axFreeSymbol, budget *axModelBudget) (map[string]string, error) {
	if !utf8.Valid(raw) {
		return nil, axBadModel("SAT response is not UTF-8")
	}
	for _, b := range raw {
		if b < ' ' && b != '\r' && b != '\n' && b != '\t' || b == 0x7f {
			return nil, axBadModel("SAT response contains a control byte")
		}
	}
	if uint64(len(raw)) > budget.limits.TokenBytes {
		return nil, axModelLimit("model lexical bytes")
	}
	if err := budget.work(uint64(len(raw))); err != nil {
		return nil, err
	}
	p := axSATParser{input: string(raw), budget: budget}
	if !p.want("sat") || !p.want("(") {
		return nil, p.fail()
	}
	definitions := make(map[string]axModelValue)
	order := make([]string, 0)
	var aliases uint64
	for token := p.read(); token != ")"; token = p.read() {
		if token != "(" || !p.want("define-fun") {
			return nil, p.fail()
		}
		name := p.read()
		if !p.want("(") || !p.want(")") {
			return nil, p.fail()
		}
		sort := p.read()
		if sort == "" || sorts[name] != sort {
			return nil, p.fail()
		}
		if _, exists := definitions[name]; exists {
			return nil, p.fail()
		}
		if uint64(len(order)) >= budget.limits.Definitions {
			return nil, axModelLimit("model definition count")
		}
		value := p.value(sort, sorts)
		if !p.want(")") {
			return nil, p.fail()
		}
		if value.alias != "" {
			aliases++
			if aliases > budget.limits.AliasEdges {
				return nil, axModelLimit("model alias edges")
			}
		}
		if err := budget.chargeCells(3); err != nil {
			return nil, err
		}
		definitions[name] = value
		order = append(order, name)
	}
	if p.read() != "" || p.err != nil {
		return nil, p.fail()
	}
	for _, symbol := range free {
		if _, exists := definitions[symbol.name]; !exists {
			return nil, p.fail()
		}
	}

	resolved := make(map[string]string, len(order))
	visiting := make(map[string]bool, len(order))
	chain := make([]string, 0)
	for _, name := range order {
		chain = chain[:0]
		current := name
		for resolved[current] == "" {
			if err := budget.work(1); err != nil {
				return nil, err
			}
			value, exists := definitions[current]
			if !exists || visiting[current] {
				return nil, axBadModel("model alias is missing or cyclic")
			}
			if value.alias == "" {
				resolved[current] = value.scalar
				break
			}
			visiting[current] = true
			chain = append(chain, current)
			current = value.alias
		}
		for _, alias := range chain {
			resolved[alias] = resolved[current]
			delete(visiting, alias)
		}
	}
	return resolved, nil
}
