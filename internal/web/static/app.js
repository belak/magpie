document.addEventListener('submit', (event) => {
  const button = event.submitter;
  if (button?.name !== 'switch_kind') return;

  const form = event.target;
  let message;
  if (form.id === 'add-item') {
    const details = [...form.querySelectorAll('#kind-details input, #kind-details select, #kind-details textarea')];
    const hasDetails = details.some((field) =>
      ['checkbox', 'radio'].includes(field.type) ? field.checked : field.value.trim());
    if (hasDetails || form.elements.year.value.trim() || form.elements.sort_title.value.trim() ||
        form.elements.notes.value.trim() || form.querySelector('[name^="copy."], [name^="wish."], [name="editing"], [name="external_id"]') ||
        form.elements.default_format?.value || form.elements.default_ripped?.value ||
        form.elements.default_wish_format?.value ||
        document.querySelector('#lookup [name="lookup"]')?.value.trim()) {
      message = 'Change kind? Only the title will be kept.';
    }
  } else if (form.id === 'import-paste') {
    const format = form.elements.format.value;
    if (format && !button.dataset.formats.split('|').includes(format)) {
      message = 'Change kind? The selected format will be cleared. Your pasted lines will be kept.';
    }
  }
  if (message && !window.confirm(message)) event.preventDefault();
});

// The setup page's format row says what's chosen inside it. The browser can
// restore an earlier choice when going back, so check on every show.
const showFormat = (radio) => {
  const summary = radio.closest('.format-picker').querySelector('.picked');
  const text = radio.parentElement.textContent.trim();
  if (summary.firstElementChild.textContent.trim() === text) return;
  summary.firstElementChild.textContent = text;
  summary.querySelector('.hint')?.remove();
};

window.addEventListener('pageshow', () => {
  document.querySelectorAll('.format-picker input:checked').forEach(showFormat);
});

document.addEventListener('change', (event) => {
  if (event.target.matches('.format-picker input')) showFormat(event.target);
});

// Tapping a format closes the list, even the one already chosen. Arrow keys
// also click radio buttons, with no detail, and shouldn't close it.
document.addEventListener('click', (event) => {
  const picker = event.target.closest('.format-picker label') && event.target.closest('.format-picker');
  if (!picker || event.detail === 0) return;
  setTimeout(() => {
    picker.open = false;
    picker.querySelector('summary').focus();
  });
});

document.addEventListener('click', (event) => {
  if (!event.target.matches('.search-clear')) return;

  const input = event.target.form.elements.q;
  input.value = '';
  input.focus();
  // The form's htmx trigger listens for input events.
  input.dispatchEvent(new Event('input', { bubbles: true }));
});

// The add page's copy and wishlist form is part of the item's form, where
// Enter would save the item.
document.addEventListener('keydown', (event) => {
  if (event.key !== 'Enter' || event.isComposing || !event.target.matches('input:not([type="checkbox"])')) return;

  const save = event.target.closest('.collection-editor')?.querySelector('button[name="draft"][value="save"]');
  if (!save) return;
  event.preventDefault();
  save.click();
});

// What opened the current copy or wishlist form, and where its row was.
let collectionOpener;
let collectionTop;

const collectionRow = (element) => element.closest('tr, .panel');

document.addEventListener('htmx:beforeRequest', (event) => {
  const { elt } = event.detail;
  collectionTop = undefined;
  if (!elt.matches('[data-collection-open]')) return;

  collectionOpener = elt.dataset.collectionOpen;
  collectionTop = collectionRow(elt).getBoundingClientRect().top;
});

document.addEventListener('htmx:afterSettle', (event) => {
  const collection = event.target;
  if (collection.id !== 'item-collection') return;

  const editor = collection.querySelector('.collection-editor');
  if (editor) {
    if (!('focus' in editor.dataset)) return;
    // Closing a form higher up moves the rows below it, so keep the new
    // form where its row was.
    if (collectionTop !== undefined) {
      window.scrollBy(0, collectionRow(editor).getBoundingClientRect().top - collectionTop);
    }
    editor.focus({ preventScroll: true });
  } else if ('focus' in collection.dataset) {
    const opener = [...collection.querySelectorAll('[data-collection-open]')]
      .find((element) => element.dataset.collectionOpen === collectionOpener);
    if (opener) opener.focus();
    else collection.focus({ preventScroll: true });
    collectionOpener = undefined;
  }
});
