package qtext

// C reads the terminating NUL (and one byte past it after an unterminated quote)
func tokenChar(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// Split cuts a string into tokens at spaces, keeping quoted strings whole.
func Split(s string) []string {
	var tokens []string
	var closing byte

	start := 0
	end := start

	n := len(s)

	i := 0

	for tokenChar(s, start) != 0 && i < n {
		for tokenChar(s, start) == ' ' {
			start++
			i++
		}

		if tokenChar(s, start) == '"' {
			closing = '"'
			start++
			i++
		} else {
			closing = ' '
		}

		end = start
		for tokenChar(s, end) != closing && i < n {
			end++
			i++
		}

		tokens = append(tokens, s[start:end])

		start = end

		if closing == '"' {
			start++
			i++
		}

	}

	return tokens
}
