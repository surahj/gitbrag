package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// regenerateFunc re-synthesizes a single accomplishment given free-text
// engineer feedback. Production callers close over the LLM provider; tests
// pass a stub.
type regenerateFunc func(model.Accomplishment, string) (model.Accomplishment, error)

// reviewInteractively walks the engineer through each accomplishment one at
// a time before the report is written, letting them accept, reject, edit,
// or regenerate-with-feedback. Reads commands from in, writes prompts to
// out. Returns the final, possibly-modified, possibly-shorter list.
//
// EOF on in (piped/non-interactive stdin) accepts the current item and
// everything remaining, rather than hanging or erroring — a run launched
// with --interactive in a non-TTY context degrades to "accept all".
func reviewInteractively(in io.Reader, out io.Writer, accs []model.Accomplishment, regenerate regenerateFunc) ([]model.Accomplishment, error) {
	if len(accs) == 0 {
		return accs, nil
	}
	scanner := bufio.NewScanner(in)
	fmt.Fprintf(out, "\nReviewing %d accomplishment%s. For each: [Enter]=accept  r=reject  e=edit  f=feedback (regenerate)  s=skip remaining (accept rest)\n",
		len(accs), plural(len(accs)))

	result := make([]model.Accomplishment, 0, len(accs))
outer:
	for i := 0; i < len(accs); i++ {
		a := accs[i]
		for {
			fmt.Fprintf(out, "\n[%d/%d] %s\n", i+1, len(accs), a.Title)
			fmt.Fprintf(out, "  Resume bullet: %s\n", a.ResumeBullet)
			fmt.Fprint(out, "> ")

			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					return nil, err
				}
				result = append(result, a)
				result = append(result, accs[i+1:]...)
				return result, nil
			}
			choice := strings.ToLower(strings.TrimSpace(scanner.Text()))

			switch choice {
			case "", "a":
				result = append(result, a)
				continue outer
			case "r":
				continue outer // dropped — not appended
			case "s":
				result = append(result, a)
				result = append(result, accs[i+1:]...)
				return result, nil
			case "e":
				fmt.Fprint(out, "  New title (blank = keep): ")
				if scanner.Scan() {
					if t := strings.TrimSpace(scanner.Text()); t != "" {
						a.Title = t
					}
				}
				fmt.Fprint(out, "  New resume bullet (blank = keep): ")
				if scanner.Scan() {
					if rb := strings.TrimSpace(scanner.Text()); rb != "" {
						a.ResumeBullet = rb
					}
				}
				// re-show the (possibly edited) item
			case "f":
				fmt.Fprint(out, "  What's wrong / what to add: ")
				if !scanner.Scan() {
					if err := scanner.Err(); err != nil {
						return nil, err
					}
					result = append(result, a)
					result = append(result, accs[i+1:]...)
					return result, nil
				}
				feedback := strings.TrimSpace(scanner.Text())
				if feedback == "" {
					continue // re-prompt this item unchanged
				}
				revised, err := regenerate(a, feedback)
				if err != nil {
					fmt.Fprintf(out, "  (regenerate failed: %v — keeping previous version)\n", err)
					continue
				}
				a = revised
				// re-show the regenerated item
			default:
				fmt.Fprintln(out, "  (unrecognized — type Enter/a/r/e/f/s)")
			}
		}
	}
	return result, nil
}
