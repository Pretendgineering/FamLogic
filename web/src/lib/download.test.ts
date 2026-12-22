import { describe, expect, it } from 'vitest';
import { feedUrl, fileNameOf } from './download';

describe('download helpers', () => {
  it('makes a safe file name', () => {
    expect(fileNameOf('Choir, with Sam / bring music!', 'ics')).toBe('Choir-with-Sam-bring-music.ics');
    expect(fileNameOf('   ', 'ics')).toBe('calendar.ics');
    expect(fileNameOf('../../etc/passwd', 'ics')).toBe('etc-passwd.ics');
  });
  it('puts the server address in front of a feed path', () => {
    expect(feedUrl('/v1/feeds/calendar/cf_abc', 'https://home.example')).toBe('https://home.example/v1/feeds/calendar/cf_abc');
  });
});
