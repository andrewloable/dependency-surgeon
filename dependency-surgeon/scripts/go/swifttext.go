package main

import (
	"bytes"
)

// swiftBlanker replaces parts of Swift source by spaces. Line breaks and positions stay.
type swiftBlanker struct {
	src, out []byte
	texts    bool
}

// blankSwift returns src without its comments and, with texts set, without the contents of its
// texts. The quotes stay, and so does the code in \( ).
func blankSwift(src []byte, texts bool) []byte {
	b := &swiftBlanker{src: src, out: bytes.Clone(src), texts: texts}
	b.code(0, false)
	return b.out
}

func (b *swiftBlanker) blank(from, to int) {
	for ; from < to; from++ {
		if b.out[from] != '\n' && b.out[from] != '\r' {
			b.out[from] = ' '
		}
	}
}

// code reads code from i on. Inside a text it stops after the ) that ends it.
func (b *swiftBlanker) code(i int, inText bool) int {
	depth := 0
	for i < len(b.src) {
		switch rest := b.src[i:]; {
		case bytes.HasPrefix(rest, []byte("//")):
			end := lineEnd(b.src, i)
			b.blank(i, end)
			i = end
		case bytes.HasPrefix(rest, []byte("/*")):
			end := blockCommentEnd(b.src, i, true)
			b.blank(i, end)
			i = end
		case rest[0] == '`': // a name in quotes can have any character
			if end := bytes.IndexAny(rest[1:], "`\n"); end >= 0 {
				i += end
			}
			i += 2
		case rest[0] == '"':
			i = b.text(i, 0)
		case rest[0] == '#':
			hashes := len(rest) - len(bytes.TrimLeft(rest, "#"))
			i += hashes
			if i < len(b.src) && b.src[i] == '"' {
				i = b.text(i, hashes)
			} else if i < len(b.src) && b.src[i] == '/' {
				i = b.pattern(i, hashes)
			}
		case rest[0] == '(':
			depth++
			i++
		case rest[0] == ')':
			i++
			if depth == 0 && inText {
				return i
			}
			depth--
		default:
			i++
		}
	}
	return min(i, len(b.src))
}

// text reads the text whose first quote is at i, behind that many #, and returns the position
// after it. A text with one quote at each end does not go on after the end of the line.
func (b *swiftBlanker) text(i, hashes int) int {
	marks := bytes.Repeat([]byte("#"), hashes)
	quote, escape := append([]byte(`"`), marks...), append([]byte(`\`), marks...)
	open := 1
	if bytes.HasPrefix(b.src[i:], []byte(`"""`)) &&
		(hashes == 0 || !bytes.Contains(b.src[i+2:lineEnd(b.src, i)], quote)) { // #"""# is a text with one quote in it
		open = 3
		quote = append([]byte(`"""`), marks...)
	}
	from := i + open // the start of what is not blanked yet
	done := func(to int) {
		if b.texts {
			b.blank(from, min(to, len(b.src)))
		}
	}
	for i = from; i < len(b.src); {
		switch rest := b.src[i:]; {
		case bytes.HasPrefix(rest, quote):
			done(i)
			return i + len(quote)
		case rest[0] == '\n' && open == 1:
			done(i)
			return i
		case bytes.HasPrefix(rest, escape):
			next := i + len(escape)
			if next < len(b.src) && b.src[next] == '(' {
				done(i)
				i = b.code(next+1, true)
				from = i
			} else if next < len(b.src) && b.src[next] == '\n' {
				i = next
			} else {
				i = next + 1
			}
		default:
			i++
		}
	}
	done(len(b.src))
	return len(b.src)
}

// pattern reads a regular expression in the form #/ /#, whose first / is at i. It takes several
// lines only when the first one is empty.
func (b *swiftBlanker) pattern(i, hashes int) int {
	limit := lineEnd(b.src, i)
	if len(bytes.TrimSpace(b.src[i+1:limit])) == 0 {
		limit = len(b.src)
	}
	end := bytes.Index(b.src[i+1:limit], append([]byte("/"), bytes.Repeat([]byte("#"), hashes)...))
	if end < 0 {
		return i + 1
	}
	if b.texts {
		b.blank(i+1, i+1+end)
	}
	return i + 1 + end + 1 + hashes
}
