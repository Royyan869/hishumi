'use client';

import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';

type ShowcaseTab = {
  id: 'for-sale' | 'auctions';
  label: string;
  panel: ReactNode;
};

export function ProfileShowcase({ tabs }: { tabs: ShowcaseTab[] }) {
  const [activeTab, setActiveTab] = useState<ShowcaseTab['id']>('for-sale');
  const tabListId = useId();
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  function selectTab(index: number) {
    const nextIndex = (index + tabs.length) % tabs.length;
    setActiveTab(tabs[nextIndex].id);
    tabRefs.current[nextIndex]?.focus();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      event.preventDefault();
      selectTab(index + 1);
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      event.preventDefault();
      selectTab(index - 1);
    } else if (event.key === 'Home') {
      event.preventDefault();
      selectTab(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      selectTab(tabs.length - 1);
    }
  }

  return (
    <div className="pt-4">
      <div aria-label="Showcase" className="flex gap-1 overflow-x-auto" role="tablist">
        {tabs.map((tab, index) => {
          const selected = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              ref={(element) => {
                tabRefs.current[index] = element;
              }}
              id={`${tabListId}-${tab.id}-tab`}
              aria-controls={`${tabListId}-${tab.id}-panel`}
              aria-selected={selected}
              className={`shrink-0 rounded-button px-3 py-2 text-sm font-medium transition ${
                selected
                  ? 'bg-brand-primary text-on-brand'
                  : 'text-ink-variant hover:bg-surface-variant hover:text-ink'
              }`}
              onClick={() => setActiveTab(tab.id)}
              onKeyDown={(event) => handleKeyDown(event, index)}
              role="tab"
              tabIndex={selected ? 0 : -1}
              type="button"
            >
              {tab.label}
            </button>
          );
        })}
      </div>

      {tabs.map((tab) => (
        <div
          key={tab.id}
          id={`${tabListId}-${tab.id}-panel`}
          aria-labelledby={`${tabListId}-${tab.id}-tab`}
          hidden={tab.id !== activeTab}
          role="tabpanel"
          tabIndex={0}
        >
          {tab.panel}
        </div>
      ))}
    </div>
  );
}
