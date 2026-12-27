/** Everything that differs between the three guides. The rest of website/ is the same in each repo. */
export default {
	repo: 'go-internals-visual-guide',
	title: 'Go Internals Visual Guide',
	description:
		'How the Go runtime works, explained with diagrams and runnable Go 1.25 examples: scheduler, channels, slices, maps, interfaces, escape analysis, GC, memory model and more.',
	heroTitle: 'Go internals explained visually',
	tagline: 'How the Go runtime really works, one mechanism per chapter, with diagrams and runnable examples.',
	topic: 'Go (programming language)',
	topicUrl: 'https://go.dev/',
	// Starlight accent scales. dark: low is a tinted background, high is text on dark. light: the reverse.
	accent: {
		dark: { low: '#0b3a45', mid: '#1aa6c4', high: '#a8ecf8' },
		light: { low: '#d6f3f9', mid: '#00718a', high: '#004656' },
	},
	sidebarExtra: [{ label: 'Start here', items: ['how-to-read'] }],
};
