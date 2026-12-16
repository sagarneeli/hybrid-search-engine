# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack
A Go API with its own index, and a static website in Vite, React and TypeScript. Chosen in the approved design.

## Users
Engineers and curious visitors, often with a minute to spare, on a laptop or phone.

## Product Purpose
Search five sets of technical documentation and see exactly why each result ranked where it did. Success is a visitor understanding keyword, meaning-based and combined search within two minutes, without signing up.

## Positioning
Every score on the page can be taken apart, every AI sentence is checked against its source, and the quality test is published whichever method wins.

## Capabilities and Constraints
- Five sites: Go, Kubernetes, PostgreSQL, Python and Rust documentation.
- Three modes: combined (the default), keyword and meaning.
- On the final test, combined and keyword search tie. Never claim that combined search is better overall.
- AI answers are limited and often busy. Highlighted passages take their place.
- The server sleeps when nobody visits and takes up to a minute to start. Saved results fill the gap and are labeled as saved.
- No accounts, cookies, analytics, or logging of questions or addresses.
- Each result names its site and license.

## Evidence on Hand
Measured results are in `eval/results.md`. There are no testimonials, customers or usage figures, and none may be invented.

## Product Principles
1. The explanation is the product. Search is how visitors reach it.
2. Publish the losses beside the wins.
3. Nothing is sent to an AI model until the visitor asks.
4. Useful from a keyboard, on a phone, and while the server is asleep.

## Accessibility & Inclusion
WCAG AA in both themes. Color is never the only cue: keyword and meaning also differ by pattern and label. Reduced motion is respected.
