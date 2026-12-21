/** Direct links that open an official form on load; the section is the one the chat's service list uses. */
const FORMS: Record<string, string> = { '/form/exam-results': 'examresults' };

export const directForm = (pathname: string): string | undefined => FORMS[pathname.replace(/\/$/, '')];
