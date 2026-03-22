import type { AuthorSummary, MessageSummary } from '@/shared/api'

export type MessageFragment =
  | { type: 'text'; value: string }
  | { type: 'mention'; value: string; userId: string; author?: AuthorSummary }
  | { type: 'link'; value: string; href: string }

const tokenPattern = /<@!?(\d+)>|https?:\/\/[^\s<]+/g

export function buildAuthorLookup(authors: Array<AuthorSummary | undefined>) {
  const lookup = new Map<string, AuthorSummary>()

  for (const author of authors) {
    if (!author?.id) {
      continue
    }

    lookup.set(author.id, author)
  }

  return lookup
}

export function buildMessageAuthorLookup(messages: MessageSummary[]) {
	const lookup = new Map<string, AuthorSummary>()

	for (const message of messages) {
		if (message.author?.id) {
			lookup.set(message.author.id, message.author)
		}

		for (const mention of message.mentions ?? []) {
			if (!mention.id) {
				continue
			}

			lookup.set(mention.id, mention)
		}
	}

	return lookup
}

export function authorDisplayName(author?: AuthorSummary) {
  return author?.global_name || author?.username || author?.id || 'Unknown'
}

export function messageFragments(content: string, authorLookup: Map<string, AuthorSummary>): MessageFragment[] {
  if (!content.trim()) {
    return []
  }

  const fragments: MessageFragment[] = []
  let lastIndex = 0

  for (const match of content.matchAll(tokenPattern)) {
    const matchText = match[0]
    const matchIndex = match.index ?? 0

    if (matchIndex > lastIndex) {
      fragments.push({ type: 'text', value: content.slice(lastIndex, matchIndex) })
    }

    if (matchText.startsWith('<@')) {
      const userId = match[1]
      const author = authorLookup.get(userId)

      fragments.push({
        type: 'mention',
        value: author ? authorDisplayName(author) : matchText,
        userId,
        author,
      })
    } else {
      const { href, text } = splitTrailingPunctuation(matchText)

      fragments.push({
        type: 'link',
        value: text,
        href,
      })

      if (text.length < matchText.length) {
        fragments.push({ type: 'text', value: matchText.slice(text.length) })
      }
    }

    lastIndex = matchIndex + matchText.length
  }

  if (lastIndex < content.length) {
    fragments.push({ type: 'text', value: content.slice(lastIndex) })
  }

  return fragments.length ? fragments : [{ type: 'text', value: content } as MessageFragment]
}

export function mentionAvatarUrl(fragment: MessageFragment) {
  return fragment.type === 'mention' ? fragment.author?.avatar_url : undefined
}

export function mentionInitial(fragment: MessageFragment) {
  return fragment.value.slice(0, 1).toUpperCase()
}

function splitTrailingPunctuation(value: string) {
  let end = value.length

  while (end > 0 && '.,!?;:'.includes(value[end - 1])) {
    end -= 1
  }

  return {
    href: value.slice(0, end),
    text: value.slice(0, end),
  }
}
