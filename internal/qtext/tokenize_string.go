package qtext

// tokenize_string.c

// C reads the terminating NUL (and one byte past it after an unterminated quote)
func tokenChar(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// Split cuts a string into tokens at spaces, keeping quoted strings whole.
func Split(str string) []string {
	var tokens []string
	var end_token byte

	p_start := 0
	p_end := p_start

	len_ := len(str)

	i := 0

	for tokenChar(str, p_start) != 0 && i < len_ {
		for tokenChar(str, p_start) == ' ' {
			p_start++
			i++
		}

		if tokenChar(str, p_start) == '"' {
			end_token = '"'
			p_start++
			i++
		} else {
			end_token = ' '
		}

		p_end = p_start
		for tokenChar(str, p_end) != end_token && i < len_ {
			p_end++
			i++
		}

		tokens = append(tokens, str[p_start:p_end])

		p_start = p_end

		if end_token == '"' {
			p_start++
			i++
		}

	}

	return tokens
}
