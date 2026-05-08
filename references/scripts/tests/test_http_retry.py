"""Tests for http_get() and http_post() retry logic in analysis_shared."""
import sys
import unittest
import urllib.error
import urllib.request
from io import BytesIO
from pathlib import Path
from unittest.mock import MagicMock, call, patch

sys.path.insert(0, str(Path(__file__).parent.parent))
import analysis_shared as shared


class FakeHTTPResponse:
    """Minimal urllib response stand-in."""
    def __init__(self, body: bytes):
        self._body = body

    def read(self) -> bytes:
        return self._body

    def __enter__(self):
        return self

    def __exit__(self, *_):
        pass


class TestHttpGetRetry(unittest.TestCase):

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_succeeds_on_third_attempt(self, mock_urlopen, mock_sleep):
        """Two URLError failures then success returns bytes; urlopen called 3 times."""
        err = urllib.error.URLError('network down')
        mock_urlopen.side_effect = [err, err, FakeHTTPResponse(b'ok')]

        result = shared.http_get('https://example.com/pkg')

        self.assertEqual(result, b'ok')
        self.assertEqual(mock_urlopen.call_count, 3)
        self.assertEqual(mock_sleep.call_count, 2)

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_returns_none_after_all_attempts_fail(self, mock_urlopen, mock_sleep):
        """Three consecutive URLErrors exhaust retries and return None."""
        err = urllib.error.URLError('timeout')
        mock_urlopen.side_effect = [err, err, err]

        result = shared.http_get('https://example.com/pkg')

        self.assertIsNone(result)
        self.assertEqual(mock_urlopen.call_count, 3)
        self.assertEqual(mock_sleep.call_count, 2)

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_5xx_retried(self, mock_urlopen, mock_sleep):
        """HTTP 503 is retried; success on second attempt returns bytes."""
        err_503 = urllib.error.HTTPError(
            url='https://example.com/pkg',
            code=503,
            msg='Service Unavailable',
            hdrs=MagicMock(get=lambda k, d=None: d),
            fp=None,
        )
        mock_urlopen.side_effect = [err_503, FakeHTTPResponse(b'data')]

        result = shared.http_get('https://example.com/pkg')

        self.assertEqual(result, b'data')
        self.assertEqual(mock_urlopen.call_count, 2)
        self.assertEqual(mock_sleep.call_count, 1)

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_4xx_not_retried(self, mock_urlopen, mock_sleep):
        """HTTP 404 is a client error; not retried, returns None immediately."""
        err_404 = urllib.error.HTTPError(
            url='https://example.com/pkg',
            code=404,
            msg='Not Found',
            hdrs=MagicMock(get=lambda k, d=None: d),
            fp=None,
        )
        mock_urlopen.side_effect = [err_404]

        result = shared.http_get('https://example.com/pkg')

        self.assertIsNone(result)
        self.assertEqual(mock_urlopen.call_count, 1)
        mock_sleep.assert_not_called()

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_429_uses_retry_after_header(self, mock_urlopen, mock_sleep):
        """HTTP 429 reads Retry-After header for the wait duration."""
        headers = MagicMock()
        headers.get = lambda k, d=None: '7' if k == 'Retry-After' else d
        err_429 = urllib.error.HTTPError(
            url='https://example.com/pkg',
            code=429,
            msg='Too Many Requests',
            hdrs=headers,
            fp=None,
        )
        mock_urlopen.side_effect = [err_429, FakeHTTPResponse(b'result')]

        result = shared.http_get('https://example.com/pkg')

        self.assertEqual(result, b'result')
        mock_sleep.assert_called_once_with(7.0)

    def test_non_https_returns_none_immediately(self):
        """http_get rejects non-HTTPS URLs without making any network call."""
        with patch('urllib.request.urlopen') as mock_urlopen:
            result = shared.http_get('http://example.com/pkg')
        self.assertIsNone(result)
        mock_urlopen.assert_not_called()


class TestHttpPostRetry(unittest.TestCase):

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_succeeds_on_second_attempt(self, mock_urlopen, mock_sleep):
        """One URLError then success; post returns bytes."""
        err = urllib.error.URLError('connection refused')
        mock_urlopen.side_effect = [err, FakeHTTPResponse(b'{"ok":true}')]

        result = shared.http_post('https://api.example.com/query', b'{}')

        self.assertEqual(result, b'{"ok":true}')
        self.assertEqual(mock_urlopen.call_count, 2)
        self.assertEqual(mock_sleep.call_count, 1)

    @patch('analysis_shared.time.sleep')
    @patch('urllib.request.urlopen')
    def test_returns_none_after_all_failures(self, mock_urlopen, mock_sleep):
        """Three URLErrors exhaust retries; post returns None."""
        err = urllib.error.URLError('refused')
        mock_urlopen.side_effect = [err, err, err]

        result = shared.http_post('https://api.example.com/query', b'{}')

        self.assertIsNone(result)
        self.assertEqual(mock_urlopen.call_count, 3)


if __name__ == '__main__':
    unittest.main()
