#!/usr/bin/env node
// Checks that the docs still cover the Laravel PHP package's README: every section of the README has a section in
// the docs, and every method, class, and option that the README's examples use appears in a Laravel PHP example.
//
// Usage: node docs/scripts/check-readme-coverage.mjs [path/to/README.md]

import fs from 'node:fs'
import path from 'node:path'

import { codeBlocks, DOCS_ROOT, markdownPages, PACKAGE_ROOT } from './lib/markdown.mjs'

const readmePath = process.argv[2] ?? path.join(PACKAGE_ROOT, '..', 'laravel-cross-eloquent-search', 'README.md')

// Each README section, and the page and anchor that cover it now.
const SECTIONS = {
    'Sponsor Us': 'introduction#sponsor-us',
    Requirements: 'installation#requirements',
    Features: 'introduction#features',
    'Blog Post': 'introduction#learning-more',
    Installation: 'installation#installing-the-package',
    'Upgrading from v2 to v3': 'upgrade-guide#upgrading-from-v2-to-v3',
    'Upgrading from v1 to v2': 'upgrade-guide#upgrading-from-v1-to-v2',
    Usage: 'searching#basic-usage',
    Wildcards: 'searching#wildcards',
    'Exact Match': 'searching#exact-match',
    'Multi-word search': 'searching#multi-word-search',
    Sorting: 'searching#sorting',
    Pagination: 'searching#pagination',
    'Query String Parameters': 'searching#query-string-parameters',
    'Constraints and scoped queries': 'columns-and-relationships#constraints-and-scoped-queries',
    'Multiple columns per model': 'columns-and-relationships#multiple-columns-per-model',
    'Search through (nested) relationships': 'columns-and-relationships#search-through-nested-relationships',
    'Full-Text Search': 'columns-and-relationships#full-text-search',
    'Sounds like': 'columns-and-relationships#sounds-like',
    'Eager load relationships': 'columns-and-relationships#eager-loading-relationships',
    'Getting results without searching': 'results#getting-results-without-searching',
    'Counting records': 'results#counting-records',
    'Model Identifier': 'results#model-identifier',
    'Standalone parser': 'results#standalone-parser',
    Testing: 'community#testing',
    Changelog: 'community#changelog',
    Contributing: 'community#contributing',
    'Other Laravel packages': 'community#other-laravel-packages',
    Security: 'community#security',
    Credits: 'community#credits',
    License: 'community#license',
    Treeware: 'community#treeware',
}

// README names that the docs leave out on purpose.
const LEFT_OUT = {
    getModelsToSearchThrough: "the README's tap example calls it, but the Searcher class has no such method",
    info: 'Log::info, from that same tap example',
    models: "the log context key of that same tap example",
    query: "request()->query(), from a comment in the README's withQueryString example",
}

const readme = fs.readFileSync(readmePath, 'utf-8')
const problems = []

const anchorsOf = (page) => {
    const file = path.join(DOCS_ROOT, `${page}.md`)

    return fs.existsSync(file) ? new Set([...fs.readFileSync(file, 'utf-8').matchAll(/\{#([\w-]+)\}|<a id="([\w-]+)"/g)].map((match) => match[1] ?? match[2])) : null
}

const headings = [...readme.matchAll(/^#{2,4} (.+)$/gm)].map(([, heading]) => heading.trim()).filter((heading) => !heading.startsWith('📺'))

for (const heading of headings) {
    const target = SECTIONS[heading]

    if (!target) {
        problems.push(`README section "${heading}" has no page in SECTIONS`)
        continue
    }

    const [page, anchor] = target.split('#')

    if (!anchorsOf(page)?.has(anchor)) {
        problems.push(`README section "${heading}" maps to ${target}, which doesn't exist`)
    }
}

const readmeCode = [...readme.matchAll(/```php\n([\s\S]*?)```/g)].map(([, code]) => code).join('\n')
const docsPhp = markdownPages()
    .flatMap((page) => codeBlocks(page).filter((block) => block.lang === 'php').map((block) => block.code))
    .join('\n')
const names = (code) => new Set([...code.matchAll(/(?:->|::)(\w+)\(|'(\w+)'\s*=>/g)].map((match) => match[1] ?? match[2]))
const documented = names(docsPhp)

for (const name of names(readmeCode)) {
    if (!documented.has(name) && !LEFT_OUT[name]) {
        problems.push(`README example name "${name}" appears in no Laravel PHP example`)
    }
}

if (problems.length) {
    console.error(problems.join('\n'))
    process.exit(1)
}

console.log(`All ${headings.length} README sections have a section in the docs, and every name in the README's examples appears in a Laravel PHP example.`)
console.log(`Left out on purpose:\n${Object.entries(LEFT_OUT).map(([name, reason]) => `- ${name}: ${reason}`).join('\n')}`)
