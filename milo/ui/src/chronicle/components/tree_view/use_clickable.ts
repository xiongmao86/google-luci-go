import { KeyboardEvent, useCallback } from 'react';

interface UseClickableOptions {
  onClick: () => void;
  // Optional: If the element is a button, it should have role="button".
  // If the element is a treeitem, it should have role="treeitem".
  // If the element is a link, it should have role="link".
  role?: string;
}

export function useClickable({ onClick, role }: UseClickableOptions) {
  const onKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        e.stopPropagation();
        onClick();
      }
    },
    [onClick],
  );

  return {
    onKeyDown,
    role,
    tabIndex: 0,
  };
}
