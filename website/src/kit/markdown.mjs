import path from 'node:path';
import { fileURLToPath } from 'node:url';

const docsRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../docs');

/**
 * The chapters are written for GitHub: relative links to .md files and a leading H1.
 * On the site the H1 comes from the title, and links must point at page URLs.
 */
export function remarkGuide({ base }) {
	return (tree, file) => {
		const first = tree.children.findIndex((n) => n.type !== 'yaml' && n.type !== 'html');
		if (tree.children[first]?.type === 'heading' && tree.children[first].depth === 1) tree.children.splice(first, 1);
		if (!file.path) return;
		if (path.relative(docsRoot, file.path).replace(/\\/g, '/').toLowerCase() === 'index.md') tidyChapterList(tree);
		walk(tree, (node) => {
			if ((node.type === 'link' || node.type === 'definition') && typeof node.url === 'string') {
				node.url = pageUrl(node.url, file.path, base) ?? node.url;
			}
		});
	};
}

/** On GitHub the home list reads "[Title](link): summary". On the site each item is a card, so drop the colon. */
function tidyChapterList(tree) {
	walk(tree, (node) => {
		if (node.type !== 'listItem') return;
		const [link, text] = node.children[0]?.children ?? [];
		if (link?.type === 'link' && text?.type === 'text') text.value = text.value.replace(/^:\s*/, '');
	});
}

function pageUrl(url, from, base) {
	const m = /^([^:#?]+\.md)(#.*)?$/.exec(url);
	if (!m || url.startsWith('/')) return;
	const target = path.relative(docsRoot, path.resolve(path.dirname(from), m[1]));
	if (target.startsWith('..')) return;
	const slug = target.replace(/\\/g, '/').replace(/\.md$/, '').replace(/(^|\/)index$/, '');
	return `${base}/${slug ? `${slug}/` : ''}${m[2] ?? ''}`;
}

function walk(node, fn) {
	fn(node);
	for (const child of node.children ?? []) walk(child, fn);
}

/**
 * Mermaid scales a diagram down to fit, so a wide one ends up with unreadable text.
 * Stop shrinking at 70% of the natural size and let the figure scroll instead.
 */
export function rehypeDiagramSize() {
	return (tree) =>
		walk(tree, (node) => {
			if (node.tagName !== 'svg' || typeof node.properties?.style !== 'string') return;
			const width = Number(/max-width:\s*([\d.]+)px/.exec(node.properties.style)?.[1]);
			if (width > 400) node.properties.style += `;min-width:${Math.round(width * 0.7)}px`;
		});
}
