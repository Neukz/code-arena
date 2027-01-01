// Solutions to the seeded reverse-string problem: read one line from stdin, print it reversed.

export type LanguageId = "python" | "javascript" | "go";

export type Outcome =
  | "accepted"
  | "wrong_answer"
  | "runtime_error"
  | "time_limit_exceeded"
  | "memory_limit_exceeded"
  | "compile_error";

const goMain = (body: string, imports = `"bufio"; "fmt"; "os"; "strings"`) =>
  `package main

import (${imports})

func main() {
${body}
}
`;

const goReadLine = `	line, _ := bufio.NewReader(os.Stdin).ReadString('\\n')
	s := strings.TrimSpace(line)`;

const goReverse = `	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	fmt.Println(string(r))`;

// Each language has a program for every outcome it can produce; only Go compiles.
export const programs: Record<LanguageId, Partial<Record<Outcome, string>>> = {
  python: {
    accepted: "print(input()[::-1])",
    wrong_answer: "print(input())",
    runtime_error: "raise SystemExit(3)",
    time_limit_exceeded: "while True:\n    pass",
    // Touches every page, so the memory is really used; the limit is 256 MB.
    memory_limit_exceeded: "x = b'x' * (1024 * 1024 * 1024)\nprint(len(x))",
  },
  javascript: {
    accepted:
      "const s = require('fs').readFileSync(0, 'utf8').trim();\nconsole.log([...s].reverse().join(''));",
    wrong_answer:
      "process.stdout.write(require('fs').readFileSync(0, 'utf8'));",
    runtime_error: "throw new Error('boom');",
    time_limit_exceeded: "for (;;) {}",
    memory_limit_exceeded:
      "const b = Buffer.alloc(1024 * 1024 * 1024, 1);\nconsole.log(b.length);",
  },
  go: {
    accepted: goMain(`${goReadLine}\n${goReverse}`),
    wrong_answer: goMain(`${goReadLine}\n	fmt.Println(s)`),
    runtime_error: goMain(`	panic("boom")`, ""),
    time_limit_exceeded: goMain(
      `	for {
	}`,
      "",
    ),
    // The limit is 512 MB; writing each page makes the memory resident.
    memory_limit_exceeded: goMain(
      `	b := make([]byte, 1<<30)
	for i := range b {
		b[i] = 1
	}
	fmt.Println(len(b))`,
      `"fmt"`,
    ),
    compile_error: "package main\n\nfunc main() {\n\tundefinedFunction()\n}\n",
  },
};

export const languages: LanguageId[] = ["python", "javascript", "go"];
