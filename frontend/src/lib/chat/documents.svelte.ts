import { deleteDocument, listDocuments, uploadDocument } from '../api/documents.ts';
import type { Document as SavedDocument } from '../api/types.ts';

/** Private uploads and which of them accompany the next message. */
export class Documents {
  list = $state<SavedDocument[]>([]);
  selected = $state<string[]>([]);
  error = $state('');
  #changed: () => void;

  constructor(changed: () => void) { this.#changed = changed; }

  load() {
    void listDocuments()
      .then(result => { this.list = result.map(({ text: _text, ...metadata }) => metadata); })
      .catch(() => { this.error = 'Saved documents could not be loaded.'; });
  }

  async upload(files: File[]) {
    this.error = '';
    for (const file of files) {
      try {
        const { text: _text, ...metadata } = await uploadDocument(file);
        this.list = [metadata, ...this.list];
      } catch (err) { this.error = err instanceof Error ? err.message : 'The file could not be extracted. Try a text, PDF, PNG, JPEG, or WebP file under 10 MiB.'; }
    }
    this.#changed();
  }

  async remove(doc: SavedDocument) {
    if (!confirm(`Delete ${doc.name} from your private documents?`)) return;
    try {
      await deleteDocument(doc.id);
      this.list = this.list.filter(item => item.id !== doc.id);
      this.selected = this.selected.filter(id => id !== doc.id);
      this.#changed();
    } catch { this.error = 'This document could not be deleted.'; }
  }

  select(id: string, checked: boolean) {
    this.selected = checked ? [...this.selected, id] : this.selected.filter(value => value !== id);
    this.#changed();
  }
}
