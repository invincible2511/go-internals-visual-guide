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
	// Shown in the home page hero and on social images. File: public/mascot.svg.
	mascot: {
		alt: 'Go gopher',
		credit:
			'The Go gopher was designed by <a href="https://go.dev/blog/gopher">Renee French</a>. Vector by <a href="https://github.com/golang-samples/gopher-vector">Takuya Ueda</a>, <a href="https://creativecommons.org/licenses/by/3.0/">CC BY 3.0</a>.',
	},
};
