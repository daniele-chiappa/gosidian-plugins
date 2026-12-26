// The answer as JSON: Claude Code's structured output (--json-schema),
// checked again here, or the text of the answer read as JSON.
import { Ajv } from "ajv";

// compile compiles a node's schema, on an Ajv of its own: one for all would
// keep every step's, and refuse a second one with the same $id.
const compile = (schema: object) => new Ajv({ allErrors: true, strict: false }).compile(schema);

// extractJSON finds the JSON value of an answer: the whole text, else the
// last ```json (or bare ```) block, else the outermost {…} or […].
export function extractJSON(text: string): { ok: true; value: unknown } | { ok: false; error: string } {
  const tries: string[] = [text.trim()];
  const blocks = [...text.matchAll(/```(?:json)?\s*\n([\s\S]*?)```/g)].map((m) => m[1].trim());
  tries.push(...blocks.reverse());
  for (const [open, close] of [["{", "}"], ["[", "]"]]) {
    const a = text.indexOf(open);
    const b = text.lastIndexOf(close);
    if (a >= 0 && b > a) tries.push(text.slice(a, b + 1));
  }
  for (const t of tries) {
    if (!t) continue;
    try {
      return { ok: true, value: JSON.parse(t) };
    } catch {
      // the next try
    }
  }
  return { ok: false, error: "the answer holds no JSON value" };
}

// check validates a value against a schema; the errors are short lines.
export function check(schema: object, value: unknown): string[] {
  let validate;
  try {
    validate = compile(schema);
  } catch (e) {
    return [`the schema is not valid: ${(e as Error).message}`];
  }
  if (validate(value)) return [];
  return (validate.errors ?? []).slice(0, 20).map((e) => `${e.instancePath || "(root)"} ${e.message}`);
}

// schemaError says whether a node's schema compiles, before running.
export function schemaError(schema: object): string {
  try {
    compile(schema);
    return "";
  } catch (e) {
    return (e as Error).message;
  }
}
