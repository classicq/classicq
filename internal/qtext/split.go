package qtext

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
	var closing byte

	start := 0
	end := start

	n := len(str)

	i := 0

	for tokenChar(str, start) != 0 && i < n {
		for tokenChar(str, start) == ' ' {
			start++
			i++
		}

		if tokenChar(str, start) == '"' {
			closing = '"'
			start++
			i++
		} else {
			closing = ' '
		}

		end = start
		for tokenChar(str, end) != closing && i < n {
			end++
			i++
		}

		tokens = append(tokens, str[start:end])

		start = end

		if closing == '"' {
			start++
			i++
		}

	}

	return tokens
}
