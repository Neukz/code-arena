import { expect, test } from "vitest";
import {
  isTerminalStatus,
  statusClass,
  statusLabel,
  verdictClass,
  verdictLabel,
} from "@/lib/verdict";

test.each([
  ["pending", false],
  ["running", false],
  ["completed", true],
  ["failed", true],
])("isTerminalStatus(%s) is %s", (status, terminal) => {
  expect(isTerminalStatus(status)).toBe(terminal);
});

test.each([
  ["pending", "Queued"],
  ["running", "Running"],
  ["completed", "Completed"],
  ["failed", "Failed"],
])("statusLabel(%s) is %s", (status, label) => {
  expect(statusLabel(status)).toBe(label);
});

test.each([
  ["accepted", "Accepted"],
  ["wrong_answer", "Wrong answer"],
  ["runtime_error", "Runtime error"],
  ["time_limit_exceeded", "Time limit exceeded"],
  ["memory_limit_exceeded", "Memory limit exceeded"],
  ["compile_error", "Compile error"],
  ["internal_error", "Internal error"],
])("verdictLabel(%s) is %s", (verdict, label) => {
  expect(verdictLabel(verdict)).toBe(label);
});

test("unknown values fall back to the raw value and a neutral style", () => {
  expect(statusLabel("paused")).toBe("paused");
  expect(verdictLabel("presentation_error")).toBe("presentation_error");
  expect(statusClass("paused")).toContain("zinc");
});

test("accepted is green, wrong answer orange, and every other verdict red", () => {
  expect(verdictClass("accepted")).toContain("green");
  expect(verdictClass("wrong_answer")).toContain("orange");
  for (const v of [
    "runtime_error",
    "time_limit_exceeded",
    "memory_limit_exceeded",
    "compile_error",
    "internal_error",
  ]) {
    expect(verdictClass(v)).toContain("red");
  }
});
