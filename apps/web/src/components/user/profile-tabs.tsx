'use client';

import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';

type ProfileTab = {
  id: string;
  label: string;
  panel: ReactNode;
};

export function ProfileTabs({ tabs }: { tabs: ProfileTab[] }) {
  const [activeTab, setActiveTab] = useState(tabs[0]?.id ?? '');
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

  if (tabs.length === 0) return null;

  return (
    <div className="mt-6 border-t border-outline-variant/60 pt-4">
      <div
        aria-label="Konten profil"
        className="flex gap-1 overflow-x-auto border-b border-outline-variant/60"
        role="tablist"
      >
        {tabs.map((tab, index) => {
          const selected = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              id={`${tabListId}-${tab.id}-tab`}
              aria-controls={`${tabListId}-${tab.id}-panel`}
              aria-selected={selected}
              ref={(element) => {
                tabRefs.current[index] = element;
              }}
              onKeyDown={(event) => handleKeyDown(event, index)}
              className={`shrink-0 border-b-2 px-4 py-3 text-sm font-medium transition ${
                selected
                  ? 'border-brand-primary text-brand-primary'
                  : 'border-transparent text-ink-variant hover:border-outline hover:text-ink'
              }`}
              onClick={() => setActiveTab(tab.id)}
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
