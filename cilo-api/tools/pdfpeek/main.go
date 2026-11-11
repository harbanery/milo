// Command pdfpeek prints the text of the first N pages of a PDF — used to
// inspect seed knowledge documents (DROID.md item 8) without loading the
// whole file into an editor.
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/ledongthuc/pdf"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: pdfpeek <file.pdf> [pages]")
		os.Exit(1)
	}
	path := os.Args[1]
	pages := 3
	if len(os.Args) > 2 {
		if parsed, err := strconv.Atoi(os.Args[2]); err == nil && parsed > 0 {
			pages = parsed
		}
	}

	file, r, err := pdf.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer file.Close()

	total := r.NumPage()
	if pages > total {
		pages = total
	}
	for index := 1; index <= pages; index++ {
		page := r.Page(index)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "page", index, ":", err)
			continue
		}
		fmt.Printf("===== PAGE %d/%d =====\n%s\n", index, total, text)
	}
}
