/**
 * Lightweight answer renderer: split content by newlines into paragraphs,
 * ordered lists ("1. ..." lines) and unordered lists ("- ..." lines).
 * No markdown library needed for Cilo's answer style.
 */

type BlockType = "p" | "ol" | "ul";

interface Block {
  type: BlockType;
  items: string[];
}

const ORDERED_PATTERN = /^(\d+)[.)]\s+(.*)$/;
const UNORDERED_PATTERN = /^[-*•]\s+(.*)$/;

export function parseAnswer(content: string): Block[] {
  const blocks: Block[] = [];
  let current: Block | null = null;

  const flush = () => {
    if (
      current &&
      (current.type === "p"
        ? current.items.join(" ").trim().length > 0
        : current.items.length > 0)
    ) {
      blocks.push(current);
    }
    current = null;
  };

  for (const rawLine of content.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) {
      flush();
      continue;
    }
    const ordered = line.match(ORDERED_PATTERN);
    const unordered = line.match(UNORDERED_PATTERN);
    if (ordered) {
      if (!current || current.type !== "ol") {
        flush();
        current = { type: "ol", items: [] };
      }
      current.items.push(ordered[2]);
    } else if (unordered) {
      if (!current || current.type !== "ul") {
        flush();
        current = { type: "ul", items: [] };
      }
      current.items.push(unordered[1]);
    } else {
      if (!current || current.type !== "p") {
        flush();
        current = { type: "p", items: [] };
      }
      current.items.push(line);
    }
  }
  flush();

  return blocks;
}

export function AnswerText({ content }: { content: string }) {
  const blocks = parseAnswer(content);

  return (
    <div className="space-y-3 text-[15px] leading-relaxed text-slate-700">
      {blocks.map((block, index) => {
        if (block.type === "ol") {
          return (
            <ol
              key={index}
              className="list-decimal space-y-1.5 pl-5 marker:font-medium marker:text-indigo-600"
            >
              {block.items.map((item, itemIndex) => (
                <li key={itemIndex}>{item}</li>
              ))}
            </ol>
          );
        }
        if (block.type === "ul") {
          return (
            <ul
              key={index}
              className="list-disc space-y-1.5 pl-5 marker:text-indigo-500"
            >
              {block.items.map((item, itemIndex) => (
                <li key={itemIndex}>{item}</li>
              ))}
            </ul>
          );
        }
        return <p key={index}>{block.items.join(" ")}</p>;
      })}
    </div>
  );
}
