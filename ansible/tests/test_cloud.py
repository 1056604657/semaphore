import json
import unittest
from unittest.mock import Mock, patch

from inventory.cloud import inventory


def response(instance, more=False):
    result = Mock(status=200)
    result.getheaders.return_value = []
    result.read.return_value = json.dumps({
        "instances": [{"id": instance, "name": "web", "internalIp": "192.0.2.8",
                       "vpcId": "vpc-test", "tags": [{"tagKey": "environment", "tagValue": "prd"}]}],
        "isTruncated": more, "nextMarker": "page2" if more else None,
    }).encode()
    return result


class InventoryTest(unittest.TestCase):
    @patch("baidubce.http.bce_http_client._send_http_request")
    def test_signed_pages_and_regions(self, send):
        send.side_effect = [response("i-a", True), response("i-b"), response("i-a")]
        data = inventory("demo", {"ak": "fake-ak", "sk": "fake-sk", "regions": ["bj", "gz"]})
        ids = ["demo__bj__i-a", "demo__bj__i-b", "demo__gz__i-a"]
        for name in ["account_demo", "tag_environment_prd", "vpc_vpc_test"]:
            self.assertEqual(data[name]["hosts"], ids)
        self.assertEqual(data["_meta"]["hostvars"][ids[0]]["ansible_host"], "192.0.2.8")
        self.assertNotIn("fake-", json.dumps(data))
        self.assertIn(b"marker=page2", send.call_args_list[1].args[2])
        for call in send.call_args_list:
            self.assertEqual(call.args[0].port, 443)
            self.assertTrue(call.args[2].startswith(b"/v2/instance?"))
            self.assertIn(b"bce-auth-v1/fake-ak/", str(call.args[3]).encode())

    def test_invalid_region(self):
        with self.assertRaises(ValueError):
            inventory("demo", {"ak": "x", "sk": "y", "regions": ["invalid/region"]})
