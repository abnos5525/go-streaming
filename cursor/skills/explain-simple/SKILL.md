---
name: explain-simple
description: >-
  Teach code and concepts in plain, non-complex language (Persian preferred when
  the user writes Persian). Use whenever the user asks for explanation, meaning,
  clarification, «یعنی چی», «متوجه نشدم», «توضیح بده», or how a function/step works.
---

# Explain Simple

## Goal
Make the user *understand*, not impress. Short, concrete, one idea at a time.

## Style
- Answer in the user's language (Persian if they wrote Persian).
- Start with the one-sentence meaning.
- Then a tiny walkthrough (numbered steps or a toy example).
- Prefer analogy over jargon; define any term in one plain phrase.
- Cite `path:line` only as a pointer — do not dump code unless they ask.
- No preambles, no "great question", no restating the question.
- If they said they didn't get it: redo simpler; do not repeat the same wording.

## Structure (default)
1. **یعنی چی:** one plain sentence
2. **قدم‌ها:** 2–5 steps max
3. **مثال کوچک:** invent a short fake input → show output shape
4. Stop. Ask one check question only if needed ("اوکی شد؟")

## Anti-patterns
- Do not stack hex/bytes/hash jargon without showing order with an example.
- Do not say "تقریباً درست" without correcting the wrong part clearly.
- Do not expand into architecture unless they ask.
