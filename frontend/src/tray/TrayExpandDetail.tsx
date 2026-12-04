import React from 'react';

export function TrayExpandDetail({
  isExpanded,
  spacingClassName,
  children,
}: {
  isExpanded: boolean;
  spacingClassName: string;
  children: React.ReactNode;
}) {
  return (
    <div
      aria-hidden={!isExpanded}
      className={`grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none ${
        isExpanded
          ? 'grid-rows-[1fr] opacity-100'
          : 'grid-rows-[0fr] opacity-0 pointer-events-none'
      }`}
    >
      <div className={`overflow-hidden ${isExpanded ? 'visible' : 'invisible'}`}>
        <div className="px-3 pb-2.5 pt-0.5 select-text">
          <div className={`relative pl-2.5 py-1 text-[11px] leading-snug ${spacingClassName}`}>
            <span
              aria-hidden="true"
              className={`pointer-events-none absolute left-0 top-0.5 bottom-0.5 w-[2px] rounded-full origin-top transition-transform duration-200 ease-out motion-reduce:transition-none ${
                isExpanded ? 'scale-y-100' : 'scale-y-0'
              }`}
              style={{ backgroundColor: 'var(--md-sys-color-primary)' }}
            />
            {children}
          </div>
        </div>
      </div>
    </div>
  );
}
