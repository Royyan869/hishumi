export interface Attribute {
  label: string;
  value: string;
}

/**
 * Generic label/value attribute list shared by the For Sale and Auction detail
 * surfaces. It carries no business rule — callers build the attributes.
 */
export function AttributeList({ attributes }: { attributes: Attribute[] }) {
  if (attributes.length === 0) return null;
  return (
    <dl className="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
      {attributes.map((attribute) => (
        <div
          key={attribute.label}
          className="flex items-baseline justify-between gap-3 border-b border-outline-variant/60 py-2"
        >
          <dt className="text-sm text-ink-variant">{attribute.label}</dt>
          <dd className="text-right text-sm font-medium">{attribute.value}</dd>
        </div>
      ))}
    </dl>
  );
}
