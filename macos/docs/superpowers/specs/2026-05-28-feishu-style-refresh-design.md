# Feishu Style Refresh Design

## Goal

Refresh the macOS SwiftUI app so it feels like a polished Feishu-style productivity tool: light gray workspace, white panels, compact information density, clear blue primary actions, subtle borders, consistent badges, and readable list/detail hierarchy.

The refresh keeps the current three-column product structure and business behavior intact. It focuses on visual system, layout hierarchy, and reusable view styling.

## Current Context

The app is a SwiftUI macOS application under `LazyTool/`. The main shell is `MainWindowView`, with a navigation sidebar, a list sidebar, and a detail area. The UI already has a basic Feishu-like blue in `Theme.swift`, but the screens are visually flat and inconsistent:

- Navigation and list columns lack clear product framing.
- Detail pages use plain white backgrounds without consistent headers or sections.
- List rows, badges, cards, chat bubbles, settings sections, and execution cards each define their own visual style.
- Empty states are mostly plain text.

## Scope

Implement a "product refresh" rather than a structural redesign.

In scope:

- Extend `Theme.swift` with Feishu-style tokens for colors, spacing, radii, strokes, shadows, and reusable UI helpers.
- Polish `NavigationSidebar` with a compact app identity area, refined selected state, and better collapsed state.
- Polish `ListSidebar` with page title, item count, optional search/action affordance, and white list rows.
- Unify list items for devices, rules, discussions, and tasks with consistent typography, status indicators, selected states, and hover-friendly geometry.
- Add consistent detail page headers and section surfaces for device details, task details, and settings.
- Refresh rule chat, discussion chat, and execution panel to use consistent bubbles, cards, input bars, badges, and step cards.
- Improve empty states with icon, title, supporting copy, and primary action where relevant.

Out of scope:

- Backend API changes.
- Model or ViewModel behavior changes.
- Third-party UI libraries.
- Large interaction changes such as command palette, drag and drop, multi-window workflows, or navigation restructuring.

## Design Direction

Use a Feishu-inspired B-side desktop interface:

- Overall workspace background: cool light gray.
- Navigation/list/detail areas: white surfaces separated by low-contrast borders.
- Primary color: Feishu blue, already represented by `Theme.primary`.
- Text: dark neutral for primary, medium neutral for secondary, soft neutral for metadata.
- Cards and rows: 8 to 10 px radius, light border, minimal shadow only where it clarifies depth.
- Buttons: icon-first where appropriate, blue for primary actions, plain/secondary for lower priority actions.
- Information density: compact but not cramped, closer to desktop productivity apps than marketing pages.

## Architecture

The implementation should remain SwiftUI-native and keep current file ownership:

- `Theme.swift` becomes the shared visual token and helper layer.
- Layout containers stay in `Views/MainWindow/`.
- Feature-specific visual updates stay in their existing feature folders.
- Shared helper views can be small private structs in the files that use them unless the same pattern appears across three or more screens.

No new dependency is needed.

## Components

### Theme Tokens

Add tokens for:

- Surface colors: app background, sidebar, panel, raised surface, hover, selected.
- Border and separator colors.
- Typography helpers for titles, section headings, row titles, metadata.
- Radii for small controls, rows, cards, and panels.
- Shadow helper for raised panels.

### Main Shell

`MainWindowView` should keep the same three columns, but use a refined background and replace raw dividers with subtle separators where useful.

Empty detail states should be replaced with a consistent centered empty state component.

### Navigation Sidebar

The sidebar should include a small app identity block when expanded and an icon identity when collapsed. Navigation items should use rounded selected backgrounds, primary blue icon/text when selected, and neutral text when idle.

### List Sidebar

The list sidebar should include:

- Header with current page title and count.
- A compact search-like field or passive filter affordance where it does not require new behavior.
- Existing collapse control styled as a utility icon button.
- Existing content rows with updated surfaces.

### Detail Pages

Device, task, and settings screens should use:

- A top title/header region.
- Section cards or panels for grouped content.
- Consistent badges for status/source/state.
- Better metric cards and log presentation.

### Chat And Execution Screens

Rule chat and discussion chat should use:

- Header bars with topic/status context.
- Distinct but restrained message bubbles.
- Feishu-style input bar with bordered white surface and blue send button.

Execution panel should use:

- Summary panel with participants and consensus status.
- Step cards with clear numbering, status hints, and consistent buttons.

## Data Flow

No data flow changes are planned. Existing bindings and ViewModels remain responsible for state:

- `AppState` continues to own current navigation and selected entities.
- Feature ViewModels continue to provide devices, rules, discussions, and tasks.
- UI components read existing state and trigger existing actions.

## Error Handling

No new network or persistence errors are introduced. Existing async actions stay unchanged.

For UI states:

- Empty selections use empty state views.
- Missing optional metrics continue to omit unavailable cards.
- Disabled actions continue to use SwiftUI disabled state.

## Testing And Verification

Run existing Swift tests after implementation:

- `swift test`

If the package can build locally, also run:

- `swift build`

Manual verification should cover:

- Expanded and collapsed navigation.
- Expanded and collapsed list sidebar.
- Device detail with and without optional metrics.
- Rule chat input and rule confirmation card.
- Discussion chat and execution panel.
- Task detail log display.
- Settings sections.

## Risks

- Existing files already contain local modifications. The implementation must preserve unrelated changes.
- SwiftUI visual changes can compile while still looking wrong, so manual UI inspection is needed after build/test.
- Adding too many shared abstractions early could make the code harder to follow. Prefer small local helper views unless repetition becomes clear.
