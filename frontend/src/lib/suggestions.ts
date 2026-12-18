import type { IconName } from '../components/atoms/Icon.svelte';

// Shown on the empty chat. Every text needs an entry in the si and ta dictionaries.
export const suggestions: { icon: IconName; text: string }[] = [
  { icon: 'document', text: 'How can I check A/L results?' },
  { icon: 'search', text: 'What do I need to look up O/L results?' },
  { icon: 'graduation', text: 'Check Grade 5 Scholarship results' },
  { icon: 'certificate', text: 'I need a copy of my birth certificate' },
  { icon: 'pin', text: 'Find my Grama Niladhari officer' },
];
