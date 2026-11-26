// Code by Zapier (JavaScript) step for the "update" path.
// Input data: text = the found message's text, pr_url and emoji from the hook.
const lines = inputData.text.split("\n").map((line) =>
  line.includes(inputData.pr_url)
    ? line.replace(/^:[a-z0-9_+-]+:/, `:${inputData.emoji}:`)
    : line,
);
output = { text: lines.join("\n") };
