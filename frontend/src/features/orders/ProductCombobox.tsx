import { useId, useState, type KeyboardEvent, type Ref } from 'react';
import { useProducts } from '../../api/queries';
import type { Product } from '../../api/types';
import { Button, Skeleton } from '../../components/ui';
import { useDebouncedValue } from '../../hooks/useDebouncedValue';
import { formatIDR } from '../../lib/format';

const RESULT_LIMIT = 8;
const SEARCH_DEBOUNCE_MS = 300;

export function productLabel(p: Product): string {
  return `${p.sku} — ${p.name}`;
}

interface Props {
  inputId: string;
  /** Accessible name for the input, e.g. "Product for item 2". */
  label: string;
  selected: Product | null;
  /** Products already used on another line. They stay visible but cannot be picked. */
  takenIds: ReadonlySet<number>;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
  inputRef?: Ref<HTMLInputElement>;
  onSelect: (product: Product) => void;
}

/**
 * Searchable product picker (ARIA combobox pattern). Results come from the server
 * (GET /api/products?search=&status=active&limit=8). It does not load the whole
 * catalogue.
 */
export function ProductCombobox({
  inputId,
  label,
  selected,
  takenIds,
  disabled = false,
  invalid = false,
  describedBy,
  inputRef,
  onSelect,
}: Props) {
  const listId = useId();
  const [text, setText] = useState(selected ? productLabel(selected) : '');
  const [editing, setEditing] = useState(false);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);

  // Browsing (not typing) shows the first 8 active products, so focus alone is useful.
  const search = useDebouncedValue(editing ? text.trim() : '', SEARCH_DEBOUNCE_MS);
  const results = useProducts({ search, status: 'active', limit: RESULT_LIMIT, sort: 'sku', order: 'asc' });
  const items = results.data?.data ?? [];

  const listVisible = open && !disabled;
  const showOptions = listVisible && results.isSuccess && items.length > 0;
  const activeId = showOptions && active >= 0 ? `${listId}-opt-${active}` : undefined;

  function choose(p: Product) {
    if (takenIds.has(p.id)) return;
    onSelect(p);
    setText(productLabel(p));
    setEditing(false);
    setOpen(false);
    setActive(-1);
  }

  function move(step: 1 | -1) {
    if (items.length === 0) return;
    setOpen(true);
    // No active row yet: ArrowDown starts at the first row, ArrowUp at the last.
    let next = active < 0 ? (step === 1 ? -1 : 0) : active;
    for (let i = 0; i < items.length; i++) {
      next = (next + step + items.length) % items.length;
      const candidate = items[next];
      if (candidate && !takenIds.has(candidate.id)) {
        setActive(next);
        return;
      }
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        move(1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        move(-1);
        break;
      case 'Enter': {
        const candidate = showOptions && active >= 0 ? items[active] : undefined;
        if (candidate) {
          e.preventDefault();
          choose(candidate);
        }
        break;
      }
      case 'Escape':
        // Close the list only. Without this the sheet would close too.
        if (open) {
          e.preventDefault();
          e.stopPropagation();
          setOpen(false);
          setActive(-1);
        }
        break;
      default:
        break;
    }
  }

  function onBlur() {
    // Typed text that was not picked is discarded. The selected product stays.
    setText(selected ? productLabel(selected) : '');
    setEditing(false);
    setOpen(false);
    setActive(-1);
  }

  return (
    <div className="combo">
      <input
        id={inputId}
        ref={inputRef}
        type="text"
        role="combobox"
        className="input"
        autoComplete="off"
        placeholder="Search SKU or name"
        value={text}
        disabled={disabled}
        aria-label={label}
        aria-expanded={listVisible}
        aria-controls={showOptions ? listId : undefined}
        aria-autocomplete="list"
        aria-activedescendant={activeId}
        aria-invalid={invalid || undefined}
        aria-describedby={describedBy}
        onChange={(e) => {
          setText(e.target.value);
          setEditing(true);
          setOpen(true);
          setActive(-1);
        }}
        onFocus={() => setOpen(true)}
        onBlur={onBlur}
        onKeyDown={onKeyDown}
      />

      {listVisible && results.isPending && (
        <div className="combo__list" aria-busy="true" role="status">
          <div className="combo__empty">
            <Skeleton height="1.2em" />
          </div>
        </div>
      )}

      {listVisible && results.isError && (
        <div className="combo__list" role="alert">
          <div className="combo__empty">
            <p className="field-error">Couldn't load products. Try again.</p>
            <Button onClick={() => void results.refetch()}>Try again</Button>
          </div>
        </div>
      )}

      {listVisible && results.isSuccess && items.length === 0 && (
        <div className="combo__list" role="status">
          <div className="combo__empty">
            {search ? (
              <>
                <p>No active product matches "{search}".</p>
                <Button variant="ghost" onClick={() => setText('')}>
                  Clear search
                </Button>
              </>
            ) : (
              <p>No active products to order.</p>
            )}
          </div>
        </div>
      )}

      {showOptions && (
        <ul
          id={listId}
          role="listbox"
          className="combo__list"
          aria-label="Products"
          // Keep focus in the input while the pointer selects an option.
          onMouseDown={(e) => e.preventDefault()}
        >
          {items.map((p, i) => {
            const taken = takenIds.has(p.id);
            return (
              <li
                key={p.id}
                id={`${listId}-opt-${i}`}
                role="option"
                aria-selected={i === active}
                aria-disabled={taken || undefined}
                className="combo__option"
                onMouseEnter={() => setActive(i)}
                onClick={() => choose(p)}
              >
                <span>{productLabel(p)}</span>
                <span className="combo__meta">
                  {taken ? 'Already in order' : `${formatIDR(p.price)} · Stock ${p.stock}`}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
