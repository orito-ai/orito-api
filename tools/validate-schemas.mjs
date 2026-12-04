// Validates YAML files against a JSON Schema (draft 2020-12) with ajv:
//
//   node tools/validate-schemas.mjs SCHEMA FILE...
//
// TestJSONSchemas runs it. ajv checks the schema against the draft 2020-12
// metaschema, and compiles each pattern as a JavaScript RegExp with the u flag:
// the ECMA-262 regular expressions that JSON Schema specifies. ajv-formats makes
// formats such as date-time assertions. yaml parses YAML 1.2, which has no
// timestamp type, so a date stays the text it is written as.
import { readFileSync } from "node:fs";
import Ajv2020 from "ajv/dist/2020.js";
import addFormats from "ajv-formats";
import { parse } from "yaml";

const [schemaPath, ...files] = process.argv.slice(2);
if (!schemaPath || files.length === 0) {
  console.error("usage: node tools/validate-schemas.mjs SCHEMA FILE...");
  process.exit(2);
}

const ajv = new Ajv2020({ allErrors: true });
addFormats(ajv);
const validate = ajv.compile(JSON.parse(readFileSync(schemaPath, "utf8")));

let failed = false;
for (const file of files) {
  let doc;
  try {
    doc = parse(readFileSync(file, "utf8"));
  } catch (err) {
    console.error(`${file}: ${err.message}`);
    failed = true;
    continue;
  }
  if (!validate(doc)) {
    failed = true;
    for (const e of validate.errors) {
      // Name the key that additionalProperties or propertyNames rejected.
      const key = e.params.additionalProperty ?? e.params.propertyName;
      console.error(`${file}: ${e.instancePath || "/"} ${e.message}${key ? `: ${key}` : ""}`);
    }
  }
}
process.exit(failed ? 1 : 0);
