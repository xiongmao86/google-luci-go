import { render } from '@testing-library/react';

import { GenAiSuspect } from '@/proto/go.chromium.org/luci/bisection/proto/v1/genai.pb';

import { GenAiCulprit } from './genai_culprit';

describe('GenAiCulprit', () => {
  it('should not render when suspect status is not in the allowed list', () => {
    const suspect = GenAiSuspect.fromPartial({
      reviewUrl: 'https://example.com/cl/123',
      reviewTitle: 'Example CL',
      verificationDetails: {
        status: 'Vindicated',
      },
    });
    const { container } = render(
      <GenAiCulprit bbid="12345" suspect={suspect} />,
    );
    expect(container.firstChild).toBeNull();
  });

  it('should render the table when suspect status is in the allowed list', () => {
    const suspect = GenAiSuspect.fromPartial({
      reviewUrl: 'https://example.com/cl/123',
      reviewTitle: 'Example CL',
      verificationDetails: {
        status: 'Confirmed Culprit',
      },
    });
    const { getByText } = render(
      <GenAiCulprit bbid="12345" suspect={suspect} />,
    );
    expect(getByText('Verification status')).toBeInTheDocument();
    expect(getByText('Suspect identified by AI Analysis')).toBeInTheDocument();
    expect(getByText('Confirmed Culprit')).toBeInTheDocument();
    expect(getByText('Example CL')).toBeInTheDocument();
  });
});
