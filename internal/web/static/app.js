document.addEventListener('submit', (event) => {
  const button = event.submitter;
  if (button?.name !== 'switch_kind') return;

  const form = event.target;
  let message;
  if (form.id === 'add-item') {
    const details = [...form.querySelectorAll('#kind-details input, #kind-details select, #kind-details textarea')];
    const hasDetails = details.some((field) =>
      ['checkbox', 'radio'].includes(field.type) ? field.checked : field.value.trim());
    if (hasDetails || form.querySelector('#new-copies select, [name="external_id"]') ||
        form.elements.default_format?.value || form.elements.default_ripped?.value ||
        document.querySelector('#lookup [name="lookup"]')?.value.trim()) {
      message = 'Change kind? Kind-specific details, lookup and copies will be reset. Title, year, sort title and notes will be kept.';
    }
  } else if (form.id === 'import-paste') {
    const format = form.elements.format.value;
    if (format && !button.dataset.formats.split('|').includes(format)) {
      message = 'Change kind? The selected format will be cleared. Your pasted lines will be kept.';
    }
  }
  if (message && !window.confirm(message)) event.preventDefault();
});

document.addEventListener('click', (event) => {
  if (!event.target.matches('.search-clear')) return;

  const input = event.target.form.elements.q;
  input.value = '';
  input.focus();
  // The form's htmx trigger listens for input events.
  input.dispatchEvent(new Event('input', { bubbles: true }));
});

let collectionOpener;

document.addEventListener('htmx:beforeRequest', (event) => {
  if (event.target.matches('[data-collection-open]')) {
    collectionOpener = event.target.getAttribute('href');
  }
});

document.addEventListener('htmx:afterSettle', (event) => {
  const collection = event.target;
  if (collection.id !== 'item-collection' || collection.querySelector('.collection-editor')) return;

  if (event.detail.requestConfig?.elt?.matches('[data-collection-cancel]')) {
    const opener = [...collection.querySelectorAll('[data-collection-open]')]
      .find((link) => link.getAttribute('href') === collectionOpener);
    (opener ?? collection).focus();
  }
  collectionOpener = undefined;
});
