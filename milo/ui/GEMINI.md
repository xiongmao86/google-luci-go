# Gemini Code Assistant Project Configuration

This document outlines the key architectural patterns, libraries, and conventions used in this project. Adhering to these guidelines will help ensure that contributions are consistent, maintainable, and align with the existing codebase.

## Core Technologies & Libraries

- **Framework:** React (`react`, `react-dom`) is the primary UI framework.
- **Build Tool:** Vite (`vite`) is used for development and building the application.
- **Language:** TypeScript (`typescript`) is used for all code.
- **State Management:** TanStack Query (`@tanstack/react-query`) is the primary tool for managing server state.
- **State Management (Legacy):** MobX (`mobx`, `mobx-state-tree`) is used in legacy portions of the application, particularly with Lit-based components. New code should not use MobX.
- **Web Components (Legacy):** Lit (`lit`) is used for web components in legacy parts of the application. New development should use React.
- **Routing:** React Router (`react-router`) handles client-side navigation.
- **Data Fetching:** TanStack Query (`@tanstack/react-query`) manages server state, caching, and data fetching.
- **API Communication:** pRPC (`@chopsui/prpc-client`) is used for making requests to backend services.
- **Testing:** Jest (`jest`) and React Testing Library (`@testing-library/react`) are used for unit and component testing.
- **Linting & Formatting:** ESLint (`eslint`) with Google's configuration and Prettier (`prettier`) enforce code style.

## Architecture & Patterns

### Project Structure

The codebase is organized into feature-based modules within the `src/` directory. A typical feature module (e.g., `src/build`, `src/authdb`) contains the following subdirectories:

- `components/`: Reusable React or Lit components specific to the feature.
- `pages/`: Top-level components that correspond to application routes.
- `hooks/`: Custom React hooks for the feature's logic.
- `tools/` or `utils/`: Utility functions and helpers.
- `store/`: Legacy MobX state models and actions. Avoid adding new code here.
- `api/` or `services/`: Functions for interacting with backend services.

### State Management

The primary tool for state management, especially for server state (fetching, caching, and synchronization), is **TanStack Query**. All new features that interact with backend data should use TanStack Query.

A legacy state management system using **MobX** and `mobx-state-tree` also exists. This is primarily used by older, Lit-based components. The central MobX store is defined in `src/common/store/store.ts`. The long-term goal is to migrate functionality away from this store. **Do not add new features or state to the MobX store.**

### Component Development (React & Lit)

- **React:** The primary and preferred choice for all new UI development. Components should be functional and use hooks.
- **Lit (Legacy):** Used for encapsulated web components in older parts of the application. These are often bridged to React. **Avoid creating new Lit components.** The goal is to migrate existing Lit components to React over time.
- **Styling:** Use Emotion (`@emotion/styled` or the `css` prop) for component-specific styles. For reusable styles or design tokens, refer to the theme defined in `src/common/themes/`.

### Data Fetching (TanStack Query)

- Use TanStack Query for all asynchronous operations that involve fetching, caching, or updating server data.
- Create custom hooks that encapsulate `useQuery` or `useMutation` for specific data entities (e.g., `useFetchBuild`).
- Default query behavior (e.g., retries, window focus refetching) is configured in `src/App.tsx`. Adhere to these defaults unless a specific query requires different behavior.

### Routing (React Router)

- Application routes are defined in `src/core/routes.ts`.
- Pages are lazy-loaded to improve performance.
- When adding a new page, define its route in the central routes file and create the corresponding page component in the relevant feature directory.

### Data Models & API Interaction

A core principle of this project is to **use the backend-defined protobuf message types directly** as the data models within the UI. The generated TypeScript types for these protos are the source of truth for data structures.

- **Avoid creating intermediate representations:** Do not create new TypeScript `interfaces` or `types` that duplicate or re-map the data from protos. This adds unnecessary maintenance overhead and can lead to inconsistencies.
- **Stability:** Backend RPCs and their associated protobufs are considered stable, long-term contracts. In contrast, UI components and layouts are expected to change more frequently. Relying on the proto-defined shapes ensures that the UI's data foundation is robust and backward-compatible.
- **API Communication:** When using pRPC to fetch data, the response should be typed with the generated protobuf message types and passed directly to components.
- **Updating Protos:** If you need to update the TypeScript representations of the protos (e.g., due to new fields being added), you can regenerate them by running `npm run gen-proto`.

### Using Context for Prop Drilling

When multiple nested components need access to the same data, React Context is used to avoid "prop drilling" (passing props down through many layers of components).

- **Structure:** The pattern is to create a `context` directory within a feature's `components` or `pages` directory. This directory typically contains:
  - `context.tsx`: Defines the `React.createContext` object.
  - `provider.tsx`: Exports a Provider component that wraps its children with the context's `.Provider` and passes down the shared data.
  - `hooks.ts`: (Optional) Exports a custom hook (e.g., `useMyFeatureContext`) to simplify consuming the context.
  - `index.ts`: Re-exports the public parts of the context module.
- **Usage:** Wrap a component subtree with the Provider component at the highest level where the shared data is available. Descendant components can then use the `useContext` hook (or the custom hook) to access the data directly.
- **Example:** See `src/test_investigation/context/` for a clear example of how `InvocationProvider` and `TestVariantProvider` supply data to their component subtrees.

## Testing

A comprehensive test suite is crucial for maintaining code quality. The project uses Jest as the test runner and React Testing Library for testing components.

- **File Location:** Test files are co-located with the code they test, using the `*.test.ts` or `*.test.tsx` extension (e.g., `build_table.tsx` and `build_table.test.tsx`).
- **Running Tests:** Run all tests with `npm run test`.
- **Component Testing:**
  - Use `@testing-library/react` to render components.
  - Query the DOM using `screen` queries in a way that reflects how users interact with the page (e.g., by role, text, label).
  - Wrap components with necessary providers (e.g., `MemoryRouter` for routing, `FakeContextProvider` for custom contexts) to create a realistic test environment.
  - Use `act` and `jest.runAllTimersAsync()` to handle asynchronous operations like data fetching and state updates.
- **Mocking:**
  - Use `jest.fn()` to mock pRPC clients and other dependencies. This allows you to control the data returned by API calls and assert that the correct requests are made.
  - The project has a set of test fakes (e.g., in `testing_tools/fakes/`) to generate consistent test data. Use these fakes whenever possible.
- **Utility Testing:**
  - For pure functions (e.g., in `tools/` or `utils/` directories), write simple tests that provide input and assert the output using Jest's matchers.

## AI Agent Workflow

When using an AI agent to modify this codebase, it should follow this workflow to ensure safety, clarity, and easy review.

### 1. Clarification & Planning

1.  **Ask Questions:** Before taking any action, the agent must ask clarifying questions to resolve any ambiguities in the user's request.
2.  **Create `plan.md`:** If it doesn't already exist, the agent must create a `plan.md` file.
3.  **Formulate the Plan:** The plan should be broken down into a series of discrete, logical implementation steps.
4.  **User Approval:** The agent must present the plan to the user and **stop**. It should only proceed after receiving explicit approval.

### 2. Preparation

1.  **Review Plan:** After getting approval, the agent should re-read the plan to ensure it still aligns with the original task.
2.  **Git Branch:** The agent must ensure it is working on a clean git branch that is up-to-date with the mainline branch.

### 3. Step-by-Step Implementation

The agent must implement the plan one step at a time. After each step is completed, the agent must:

1.  **Mark Step as Done:** Update the `plan.md` file to mark the current step as complete.
2.  **Verification:** Run the build (`npm run build`), linter (`npm run lint`), and **only the tests relevant to the changes**. All checks must pass before proceeding. To run specific tests, use a command like `npx jest <path_to_test_file>`.
3.  **Commit:** Commit the changes with a clear commit message corresponding to the completed step.

This step-by-step process with intermediate commits allows for faster, more focused code reviews and makes it easy to rewind the implementation to any point if a different approach is needed.


## Code Conventions

- **Imports:** Use absolute path aliases (`@/` for `src/`, `@root/` for the project root) for imports to avoid long relative paths.
- **Typing:** Adhere to the strict TypeScript configuration. Provide explicit types where they cannot be inferred.
- **File Naming:** Use kebab-case for directories and camelCase or PascalCase for files (e.g., `build-page/`, `BuildPage.tsx`, `useBuildData.ts`).
- **Linting:** All code must pass the ESLint checks. Run `npm run lint` to check your code before committing.
- **Testing:** New features and bug fixes should be accompanied by tests. Place test files alongside the source files (`*.test.ts` or `*.spec.ts`).
