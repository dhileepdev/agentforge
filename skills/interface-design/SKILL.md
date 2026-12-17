---
name: interface-design
description: Establish a product-specific visual direction and reviewable design contract for web, desktop, and mobile interfaces. Use before implementing or substantially changing user-visible screens.
---

# Interface design

Turn product requirements into an interface direction that is recognizable, usable, and ready for implementation. This skill describes a design workflow; it does not spawn agents or install tools.

## Start with the product

Read the accepted requirements, existing interface, brand assets, and `docs/DESIGN.md`. Identify the users, the task each screen supports, the primary action, the information that must be visible, and constraints from the actual platform. Preserve an accepted design system unless the owner approves a change.

When no direction exists, derive one visual idea from the product's name, materials, workflow, audience, or real content. State the idea in one sentence. Avoid generic category styling and avoid importing a visual reference's branding, copy, imagery, or exact layout. If useful references are available, inspect two or three and record the specific hierarchy, density, navigation, or interaction decisions that apply.

## Define before building

Complete a focused design contract in `docs/DESIGN.md`:

- Screen map, user flow, information hierarchy, and primary action.
- Visual direction tied to the product and its real audience.
- Existing or proposed color, type, spacing, and shape tokens.
- Real content and assets available; mark assumptions instead of inventing proof or product claims.
- Responsive behavior and target narrow and wide viewports.
- Loading, empty, error, success, disabled, and permission states that matter.
- Keyboard, focus, semantic, contrast, and reduced-motion requirements.
- Shared component boundaries and rendered review checks.

Keep the contract small enough to review. Mark it `draft` until the owner accepts product-level direction or any material brand change.

## Quality bar

- Let real user tasks and content determine page structure, density, and emphasis.
- Make typography, spacing, color, and interaction states consistent through tokens.
- Use imagery, icons, animation, and depth only when they help explain the product or task.
- Give empty and error states useful next steps; use realistic content to expose wrapping and overflow.
- Support keyboard use, visible focus, reduced motion, readable contrast, and small-screen layouts.
- Prefer existing components and dependencies. Do not add a design system or UI library without a concrete need and owner approval.

## Handoff

Give the frontend engineer the accepted design contract, routes or components in scope, implementation constraints, target viewport sizes, and observable acceptance checks. Review the rendered result at those sizes and list mismatches as specific fixes. Do not claim a browser or accessibility review unless it was performed.
